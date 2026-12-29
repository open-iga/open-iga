package api

import (
	"log/slog"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	codegenMiddleware "github.com/oapi-codegen/nethttp-middleware"
	"github.com/open-iga/core/internal/api/generated"
	"github.com/open-iga/core/internal/api/handler"
	"github.com/open-iga/core/internal/api/middleware"
	"github.com/open-iga/core/internal/common"
	"github.com/open-iga/core/internal/contract"
)

const apiPrefix = "/api"

func NewRouter(appConfig *common.AppConfig, logger *slog.Logger, application *contract.RuntimeApplication) http.Handler {
	return newRouter(appConfig, logger, application, newEmbeddedConsoleHandler())
}

func newRouter(appConfig *common.AppConfig, logger *slog.Logger, application *contract.RuntimeApplication, consoleHandler http.Handler) http.Handler {
	apiRouter := buildAPIRouter(appConfig, logger, application)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isAPIPath(r.URL.Path) {
			apiRouter.ServeHTTP(w, r)

			return
		}

		consoleHandler.ServeHTTP(w, r)
	})
}

func buildAPIRouter(appConfig *common.AppConfig, logger *slog.Logger, application *contract.RuntimeApplication) *chi.Mux {
	reqMiddleware := middleware.NewMiddleware(appConfig, logger, application)
	reqHandler := handler.NewHandler(appConfig, logger, application)

	spec, err := generated.GetSpec()
	if err != nil {
		panic(err)
	}

	router := chi.NewRouter()

	router.Use(codegenMiddleware.OapiRequestValidator(spec))
	router.Use(reqMiddleware.AuthnMiddleware)
	serverInterface := generated.NewStrictHandler(reqHandler, []generated.StrictMiddlewareFunc{
		reqMiddleware.AuthzStrictMiddleware,
	})
	generated.HandlerFromMux(serverInterface, router)

	return router
}

func isAPIPath(requestPath string) bool {
	return requestPath == apiPrefix || strings.HasPrefix(requestPath, apiPrefix+"/")
}
