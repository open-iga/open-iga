package api

import (
	"log/slog"
	"net/http"
	"path"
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

// NewLeanRouter builds a router that serves /api with bearer-token auth and returns 404 for the console, auth routes, and /api/v1/users.
func NewLeanRouter(appConfig *common.AppConfig, logger *slog.Logger, application *contract.RuntimeApplication, token string) http.Handler {
	reqMiddleware := middleware.NewMiddleware(appConfig, logger, application)
	apiRouter := buildAPIRouter(appConfig, logger, application, reqMiddleware, reqMiddleware.LeanAuthnMiddleware(token))

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isAPIPath(r.URL.Path) || isLeanBlockedPath(r.URL.Path) {
			http.NotFound(w, r)

			return
		}

		apiRouter.ServeHTTP(w, r)
	})
}

func newRouter(appConfig *common.AppConfig, logger *slog.Logger, application *contract.RuntimeApplication, consoleHandler http.Handler) http.Handler {
	reqMiddleware := middleware.NewMiddleware(appConfig, logger, application)
	apiRouter := buildAPIRouter(appConfig, logger, application, reqMiddleware, reqMiddleware.AuthnMiddleware)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isAPIPath(r.URL.Path) {
			apiRouter.ServeHTTP(w, r)

			return
		}

		consoleHandler.ServeHTTP(w, r)
	})
}

func buildAPIRouter(appConfig *common.AppConfig, logger *slog.Logger, application *contract.RuntimeApplication, reqMiddleware *middleware.Middleware, authnMiddleware func(http.Handler) http.Handler) *chi.Mux {
	reqHandler := handler.NewHandler(appConfig, logger, application)

	spec, err := generated.GetSpec()
	if err != nil {
		panic(err)
	}

	router := chi.NewRouter()

	router.Use(codegenMiddleware.OapiRequestValidator(spec))
	router.Use(authnMiddleware)
	serverInterface := generated.NewStrictHandler(reqHandler, []generated.StrictMiddlewareFunc{
		reqMiddleware.AuthzStrictMiddleware,
	})
	generated.HandlerFromMux(serverInterface, router)

	return router
}

func isAPIPath(requestPath string) bool {
	return requestPath == apiPrefix || strings.HasPrefix(requestPath, apiPrefix+"/")
}

func isLeanBlockedPath(requestPath string) bool {
	cleaned := path.Clean(requestPath)

	return cleaned == "/api/v1/auth" ||
		strings.HasPrefix(cleaned, "/api/v1/auth/") ||
		cleaned == "/api/v1/users" ||
		strings.HasPrefix(cleaned, "/api/v1/users/")
}
