package wasm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	extism "github.com/extism/go-sdk"
	"github.com/open-iga/core/internal/common"
	"github.com/open-iga/core/internal/contract"
	"github.com/open-iga/core/internal/domain"
	"github.com/tetratelabs/wazero"
)

const compilationCacheDirPerms = 0o700

var _ contract.ConnectorRuntime = (*ConnectorRuntime)(nil)

// ConnectorDispatchEnvelope is the JSON sent as the wasm `dispatch` input: an invocation plus the
// config the runtime scoped to it. The json tags are the connector SDK dispatcher's wire contract.
type ConnectorDispatchEnvelope struct {
	Kind            domain.ConnectorKind `json:"__kind"`
	ManagedResource string               `json:"__managedResource"`
	Type            string               `json:"__type"`
	Config          map[string]string    `json:"config"`
	Input           json.RawMessage      `json:"input"`
}

// connectorEntry is a one-shot future for a compile: ready closes when the compile finishes,
// after which compiled/err are set and safe to read (the close establishes happens-before).
// Execute waits on ready instead of racing the background compile. configs and endpoints are
// resolved synchronously up front (not gated by the compile), keyed by domain.OperationKey:
// configs are what the dispatcher receives, endpoints gate egress per operation. Both are
// read-only and shared by every Execute.
type connectorEntry struct {
	ready     chan struct{}
	compiled  *extism.CompiledPlugin
	err       error
	configs   map[string]map[string]string
	endpoints map[string][]domain.ResolvedEndpoint
}

func NewConnectorRuntime(logger *slog.Logger, emailSender contract.EmailSender) *ConnectorRuntime {
	return &ConnectorRuntime{
		logger:            logger,
		httpClient:        newSecureClient(),
		verifiedWasmBytes: common.SyncMap[string, []byte]{},
		connectors:        common.SyncMap[string, *connectorEntry]{},
		compiles:          sync.WaitGroup{},
		emailSender:       emailSender,
		compilationCache:  nil,
	}
}

// NewConnectorRuntimeWithCacheDir creates a runtime with an on-disk compilation cache for short-lived CLI runs.
func NewConnectorRuntimeWithCacheDir(logger *slog.Logger, emailSender contract.EmailSender, cacheDir string) *ConnectorRuntime {
	runtime := NewConnectorRuntime(logger, emailSender)
	runtime.compilationCache = openCompilationCache(cacheDir, logger)

	return runtime
}

func (c *ConnectorRuntime) Close(ctx context.Context) error {
	c.compiles.Wait()
	if c.compilationCache == nil {
		return nil
	}

	if err := c.compilationCache.Close(ctx); err != nil {
		return fmt.Errorf("close compilation cache: %w", err)
	}

	return nil
}

func openCompilationCache(cacheDir string, logger *slog.Logger) wazero.CompilationCache {
	if cacheDir == "" {
		return nil
	}

	if err := os.MkdirAll(cacheDir, compilationCacheDirPerms); err != nil {
		logger.Warn("failed to create wasm compilation cache directory, compiling without disk cache", "dir", cacheDir, "err", err)

		return nil
	}

	cache, err := wazero.NewCompilationCacheWithDir(cacheDir)
	if err != nil {
		logger.Warn("failed to open wasm compilation cache, compiling without disk cache", "dir", cacheDir, "err", err)

		return nil
	}

	return cache
}

func cacheKey(connectorURL string, hash string) string {
	return connectorURL + "@" + hash
}

// CompileConnector resolves the connector's endpoints from the environment and caches a compiled
// plugin under url+hash. Called post-approval (onboarding) and at startup — by which point the
// required env is guaranteed set (MissingRequiredEnvVars), and every endpoint var is required.
//
// Endpoints resolve synchronously (fast, and available immediately for egress gating). The
// CPU-heavy compile — fetch+verify+NewCompiledPlugin — runs in the background on a detached
// context so startup/onboarding returns fast; the entry is published before it starts, so an
// Execute arriving mid-compile waits (on ready) rather than missing. A failed compile is dropped
// so a later call retries. No-op if already cached.
func (c *ConnectorRuntime) CompileConnector(ctx context.Context, connectorURL string, hash string, spec *domain.ConnectorSpec) {
	key := cacheKey(connectorURL, hash)
	// Execute asks for this on every call, so a cached connector must cost no more than a lookup.
	if _, cached := c.connectors.Load(key); cached {
		return
	}

	entry := &connectorEntry{ready: make(chan struct{}), configs: spec.ScopedConfigs(), endpoints: spec.ResolveEndpoints(c.logger), err: nil, compiled: nil}
	if _, loaded := c.connectors.LoadOrStore(key, entry); loaded {
		return
	}

	c.compiles.Add(1)
	go func() {
		defer c.compiles.Done()
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Minute)
		defer cancel()

		c.logger.Info("compiling connector into cache", "key", key)

		var wasmData []byte
		if wasmData, entry.err = c.loadConnectorWasm(ctx, connectorURL, hash); entry.err == nil {
			manifest := extism.Manifest{
				Wasm: []extism.Wasm{extism.WasmData{Data: wasmData}},
				// Extism's built-in HTTP is disabled so all egress must go through our gated fetch host function
				AllowedHosts: nil,
				Memory:       &extism.ManifestMemory{MaxPages: maxConnectorMemoryPages},
				Timeout:      connectorExecutionTimeoutMs,
			}
			entry.compiled, entry.err = c.compilePlugin(ctx, manifest, spec)
		}
		close(entry.ready)

		if entry.err != nil {
			c.logger.Error("failed to compile connector", "url", connectorURL, "hash", hash, "err", entry.err)
			c.connectors.Delete(key)
			return
		}
		c.logger.Info("compiled connector into cache", "key", key)
	}()
}

func (c *ConnectorRuntime) loadConnectorWasm(ctx context.Context, connectorURL string, hash string) ([]byte, error) {
	if cached, ok := c.verifiedWasmBytes.Load(cacheKey(connectorURL, hash)); ok {
		return cached, nil
	}

	if filepath.IsAbs(connectorURL) {
		return c.readVerifiedLocalConnector(connectorURL, hash)
	}

	return c.FetchVerifiedConnector(ctx, connectorURL, hash)
}

// ReadLocalConnector reads at most the max connector size, so a large file cannot use up the memory.
func ReadLocalConnector(path string) ([]byte, error) {
	//nolint:gosec // path is the --wasm flag of the CLI user or the path saved from it, never input from the HTTP API
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open connector: %w", err)
	}
	defer func() { _ = file.Close() }()

	wasmData, err := io.ReadAll(io.LimitReader(file, maxConnectorSize+1))
	if err != nil {
		return nil, fmt.Errorf("read connector: %w", err)
	}

	if len(wasmData) > maxConnectorSize {
		return nil, fmt.Errorf("connector exceeds max size of %d bytes", maxConnectorSize)
	}

	return wasmData, nil
}

func (c *ConnectorRuntime) readVerifiedLocalConnector(path string, expectedHash string) ([]byte, error) {
	if expectedHash == "" {
		return nil, fmt.Errorf("hash required for the connector path %s", path)
	}

	wasmData, err := ReadLocalConnector(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("local connector %s was not found: the file was moved or deleted", path)
	}

	if err != nil {
		return nil, fmt.Errorf("read local connector %s: %w", path, err)
	}

	if sha256Hex(wasmData) != expectedHash {
		return nil, fmt.Errorf("local connector %s hash mismatch: the file changed after it was added", path)
	}

	c.verifiedWasmBytes.LoadOrStore(cacheKey(path, expectedHash), wasmData)

	return wasmData, nil
}

func (c *ConnectorRuntime) compilePlugin(ctx context.Context, manifest extism.Manifest, spec *domain.ConnectorSpec) (*extism.CompiledPlugin, error) {
	hostFuncs := c.hostFunctions(spec)
	if c.compilationCache != nil {
		cachedConfig := extism.PluginConfig{
			EnableWasi:    true,
			RuntimeConfig: wazero.NewRuntimeConfig().WithCompilationCache(c.compilationCache),
		}

		compiled, err := extism.NewCompiledPlugin(ctx, manifest, cachedConfig, hostFuncs)
		if err == nil {
			return compiled, nil
		}

		// Fall back to uncached compilation so read-only disk cache never blocks execution
		c.logger.Warn("compiling connector with disk cache failed, retrying without disk cache", "err", err)
	}

	compiled, err := extism.NewCompiledPlugin(ctx, manifest, extism.PluginConfig{EnableWasi: true}, hostFuncs)
	if err != nil {
		return nil, fmt.Errorf("compile plugin: %w", err)
	}

	return compiled, nil
}

// Execute runs one invocation on the connector cached for url+hash. It derives a fresh instance
// (own linear memory, so concurrent Executes don't collide), calls the wasm `dispatch` export
// with the invocation, and returns the connector's raw JSON output.
// TODO: Gate execution until all the connectors are complied and limit maximum number of execution
func (c *ConnectorRuntime) Execute(ctx context.Context, connectorURL string, hash string, invocation domain.ConnectorInvocation) ([]byte, error) {
	entry, ok := c.connectors.Load(cacheKey(connectorURL, hash))
	if !ok {
		return nil, fmt.Errorf("connector not loaded for %s", connectorURL)
	}

	// Wait for an in-flight background compile rather than racing it
	select {
	case <-ctx.Done():
		return nil, fmt.Errorf("waiting for connector %s: %w", connectorURL, ctx.Err())
	case <-entry.ready:
	}
	if entry.err != nil {
		return nil, fmt.Errorf("connector not compiled for %s: %w", connectorURL, entry.err)
	}

	// Config is the Host's isolation boundary: the runtime looks it up itself, scoped to this
	// operation (module + operation config, from env) — never taken from the caller.
	key := domain.OperationKey(invocation.Kind, invocation.ManagedResource, invocation.Type)
	config, ok := entry.configs[key]
	if !ok {
		return nil, fmt.Errorf("connector %s declares no operation %s", connectorURL, key)
	}
	envelope := ConnectorDispatchEnvelope{
		Kind:            invocation.Kind,
		ManagedResource: invocation.ManagedResource,
		Type:            invocation.Type,
		Config:          config,
		Input:           invocation.Input,
	}
	payload, err := json.Marshal(envelope)
	if err != nil {
		return nil, fmt.Errorf("marshal dispatch envelope: %w", err)
	}

	// Scope egress to this operation's endpoints: the fetch host function reads them off the ctx.
	ctx = withAllowedEndpoints(ctx, entry.endpoints[key])
	ctx = withEmailRecipient(ctx, invocation.EmailRecipient)

	// TODO: do not pass the request context; pass a new context with a timeout. A client
	// disconnect would otherwise cancel a mutating action mid-flight and leave the target system
	// half-updated.
	// wazero's default wall clock is frozen at 2022-01-01, which breaks time-based signing (e.g. AWS SigV4)
	instance, err := entry.compiled.Instance(ctx, extism.PluginInstanceConfig{ModuleConfig: wazero.NewModuleConfig().WithSysWalltime()})
	if err != nil {
		return nil, fmt.Errorf("instantiate connector: %w", err)
	}
	defer func() { _ = instance.Close(ctx) }()

	return callDispatch(ctx, instance, payload)
}

// callDispatch calls the wasm `dispatch` export. It returns 0 ok / 1 error; on error the output
// holds {"error": ...}. The runtime can also return its own error next to that output, so the
// connector's message is read either way.
func callDispatch(ctx context.Context, instance *extism.Plugin, payload []byte) ([]byte, error) {
	exit, out, err := instance.CallWithContext(ctx, "dispatch", payload)
	if exit != 0 || err != nil {
		return nil, dispatchError(out, err)
	}
	// The connector can also report a failure with exit 0, so an {"error": ...} output always counts as one.
	if _, failed := connectorErrorMessage(out); failed {
		return nil, dispatchError(out, nil)
	}

	return out, nil
}

// connectorErrorMessage returns the message of an {"error": ...} output; no operation's success
// output has an error field.
func connectorErrorMessage(out []byte) (string, bool) {
	var failure struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(out, &failure) != nil || failure.Error == "" {
		return "", false
	}
	return failure.Error, true
}

// dispatchError builds the error of a failed dispatch: the connector's {"error": ...} message when
// the output has one (else the raw output), plus the runtime's own error when there is one.
func dispatchError(out []byte, runtimeErr error) error {
	message, ok := connectorErrorMessage(out)
	if !ok {
		message = string(out)
	}

	if runtimeErr != nil {
		return fmt.Errorf("connector dispatch failed: %s: %w", message, runtimeErr)
	}
	return fmt.Errorf("connector dispatch failed: %s", message)
}
