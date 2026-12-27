package cli

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/open-iga/core/internal/contract"
	"github.com/open-iga/core/internal/domain"
)

const (
	cacheAppDir              = "open-iga"
	validationCacheSubDir    = "connector-manifests"
	compilationCacheSubDir   = "wasm-cache"
	validationCacheDirPerms  = 0o700
	validationCacheFilePerms = 0o600
)

// loadOrValidateConnector reuses the cached manifest when wasmData's sha256 was already validated, skipping WASM
// validation. Cache errors fall back to running full validation.
func loadOrValidateConnector(ctx context.Context, runtime contract.ConnectorRuntime, wasmPath string, wasmData []byte, logger *slog.Logger) (*domain.ConnectorSpec, string, error) {
	sum := sha256.Sum256(wasmData)
	hash := hex.EncodeToString(sum[:])

	if spec, ok := loadCachedConnector(runtime, wasmPath, wasmData, hash, logger); ok {
		return spec, hash, nil
	}

	spec, manifest, validatedHash, err := runtime.ValidateLocalConnector(ctx, wasmPath, wasmData)
	if err != nil {
		return nil, "", fmt.Errorf("%s is not a valid connector, build it with the connector SDK: %w", wasmPath, err)
	}

	saveCachedManifest(validatedHash, manifest, logger)

	return spec, validatedHash, nil
}

func loadCachedConnector(runtime contract.ConnectorRuntime, wasmPath string, wasmData []byte, hash string, logger *slog.Logger) (*domain.ConnectorSpec, bool) {
	manifest, ok := readCachedManifest(hash)
	if !ok {
		return nil, false
	}

	spec, _, err := runtime.LoadLocalConnector(wasmPath, wasmData, manifest)
	if err != nil {
		logger.Warn("cached connector manifest is invalid, revalidating", "hash", hash, "err", err)

		return nil, false
	}

	return spec, true
}

func getCacheSubDir(subDir string) (string, error) {
	baseDir, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("locate user cache directory: %w", err)
	}

	return filepath.Join(baseDir, cacheAppDir, subDir), nil
}

func getValidationCacheDir() (string, error) {
	return getCacheSubDir(validationCacheSubDir)
}

func getCompilationCacheDir(logger *slog.Logger) string {
	cacheDir, err := getCacheSubDir(compilationCacheSubDir)
	if err != nil {
		logger.Warn("failed to locate wasm compilation cache directory", "err", err)

		return ""
	}

	return cacheDir
}

func readCachedManifest(hash string) ([]byte, bool) {
	cacheDir, err := getValidationCacheDir()
	if err != nil {
		return nil, false
	}

	root, err := os.OpenRoot(cacheDir)
	if err != nil {
		return nil, false
	}
	defer func() { _ = root.Close() }()

	manifest, err := root.ReadFile(hash + ".json")
	if err != nil {
		return nil, false
	}

	return manifest, true
}

func saveCachedManifest(hash string, manifest []byte, logger *slog.Logger) {
	cacheDir, err := getValidationCacheDir()
	if err != nil {
		logger.Warn("failed to locate validation cache directory", "err", err)

		return
	}

	if err := writeCachedManifest(cacheDir, hash, manifest); err != nil {
		logger.Warn("failed to cache validated connector manifest", "hash", hash, "err", err)
	}
}

func writeCachedManifest(cacheDir string, hash string, manifest []byte) error {
	if err := os.MkdirAll(cacheDir, validationCacheDirPerms); err != nil {
		return fmt.Errorf("create validation cache directory: %w", err)
	}

	root, err := os.OpenRoot(cacheDir)
	if err != nil {
		return fmt.Errorf("open validation cache directory: %w", err)
	}
	defer func() { _ = root.Close() }()

	if err := root.WriteFile(hash+".json", manifest, validationCacheFilePerms); err != nil {
		return fmt.Errorf("write manifest cache file: %w", err)
	}

	return nil
}
