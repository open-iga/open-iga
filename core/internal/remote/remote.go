package remote

import (
	"log/slog"

	"github.com/open-iga/core/internal/common"
	"github.com/open-iga/core/internal/contract"
	"github.com/open-iga/core/internal/remote/connector_runtime/wasm"
	"github.com/open-iga/core/internal/remote/email_sender"
	"github.com/open-iga/core/internal/remote/oauth2_client"
	"github.com/open-iga/core/internal/remote/workflow_engine"
)

// NewRemote creates runtime remotes that could be injected into the application layer
func NewRemote(appConfig *common.AppConfig, logger *slog.Logger) *contract.RuntimeRemote {
	remotes := newBaseRemote(appConfig, logger)
	remotes.Oauth2Clients = contract.Oauth2Clients{
		contract.Google: oauth2_client.NewGoogleOauth2Client(appConfig, logger),
	}

	return remotes
}

// NewLeanRemote creates runtime remotes for lean mode, without OAuth2 clients.
func NewLeanRemote(appConfig *common.AppConfig, logger *slog.Logger) *contract.RuntimeRemote {
	return newBaseRemote(appConfig, logger)
}

func newBaseRemote(appConfig *common.AppConfig, logger *slog.Logger) *contract.RuntimeRemote {
	return &contract.RuntimeRemote{
		Oauth2Clients:    nil,
		ConnectorRuntime: wasm.NewConnectorRuntime(logger, email_sender.NewSmtpEmailSender(appConfig.Smtp)),
		WorkflowEngine:   workflow_engine.NewEngine(appConfig.Database.URL, logger),
	}
}
