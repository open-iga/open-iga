package contract

import (
	"context"
	"time"

	"github.com/open-iga/core/internal/domain"
)

type Provider string

const (
	Google Provider = "google"
)

type Oauth2ClientAdapter interface {
	// GetConsentDetails generates a random state and returns the URL for the Oauth2 consent page along with the state
	GetConsentDetails(ctx context.Context) (*domain.ConsentDetails, error)

	// FetchOauthUser exchanges the authorization code for an access token and then uses that token to fetch the user's profile information
	FetchOauthUser(ctx context.Context, code string) (*domain.OauthUser, error)
}

type Oauth2Clients map[Provider]Oauth2ClientAdapter

type ConnectorRuntime interface {
	ValidateConnectorByURL(ctx context.Context, url string, hash string) (*domain.ConnectorSpec, error)
	// FetchVerifiedConnector downloads a connector WASM module over HTTPS and returns its bytes only when the sha256 matches hash.
	FetchVerifiedConnector(ctx context.Context, url string, hash string) ([]byte, error)
	// ValidateLocalConnector validates a local WASM module and returns its spec, raw manifest bytes, and sha256 hash.
	ValidateLocalConnector(ctx context.Context, path string, wasmData []byte) (*domain.ConnectorSpec, []byte, string, error)
	// LoadLocalConnector registers an already-validated local WASM module from its cached manifest bytes.
	LoadLocalConnector(path string, wasmData []byte, manifest []byte) (*domain.ConnectorSpec, string, error)
	// CompileConnector resolves endpoints from the environment and caches a compiled connector for
	// url+hash. Called post-approval and at startup, once the env is guaranteed complete.
	CompileConnector(ctx context.Context, url string, hash string, spec *domain.ConnectorSpec)
	// Execute runs one invocation on the connector cached for url+hash, returning its raw JSON output.
	Execute(ctx context.Context, url string, hash string, invocation domain.ConnectorInvocation) ([]byte, error)
	// Close releases resources held by the runtime, such as an on-disk compilation cache.
	Close(ctx context.Context) error
}

// EmailSender delivers a rendered email. It fails with domain.ErrEmailNotConfigured when no mail server is set.
type EmailSender interface {
	Send(ctx context.Context, email *domain.Email) error
}

// WorkflowEngine runs workflow runs durably: a run survives a restart.
type WorkflowEngine interface {
	// Launch starts the engine with the step runner that executes each step, the finisher it calls after all steps of a run succeeded, and the starter it calls on each tick of a schedule.
	// It saves the default cron of each workflow type and gives each a queue of one run. It also picks up runs left from before a restart.
	Launch(ctx context.Context, workflowStepRunner domain.WorkflowStepRunner, workflowRunFinisher domain.WorkflowRunFinisher, workflowTypes map[domain.WorkflowType]domain.WorkflowTypeSpec, scheduledWorkflowStarter domain.ScheduledWorkflowStarter) error
	// Start begins a run under the given id. It fails with domain.ErrWorkflowRunActive while a run of the same workflow is active. All steps run in parallel.
	Start(ctx context.Context, runId string, run domain.WorkflowRun) error
	Get(ctx context.Context, runId string) (domain.WorkflowRunState, error)
	Shutdown(timeout time.Duration)
}

type RuntimeRemote struct {
	Oauth2Clients    Oauth2Clients
	ConnectorRuntime ConnectorRuntime
	WorkflowEngine   WorkflowEngine
}
