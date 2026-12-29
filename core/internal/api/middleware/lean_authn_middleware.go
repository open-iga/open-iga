package middleware

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"net/http"
	"slices"
	"strings"

	"github.com/open-iga/core/internal/domain"
)

const bearerPrefix = "Bearer "

type leanAuthErrorResponse struct {
	Message string `json:"message"`
}

// LeanAuthnMiddleware authenticates requests with a static bearer token and assigns the admin role.
func (m *Middleware) LeanAuthnMiddleware(token string) func(http.Handler) http.Handler {
	expectedHash := sha256.Sum256([]byte(token))

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if slices.Contains(NoAuthPath, r.URL.Path) {
				next.ServeHTTP(w, r)

				return
			}

			presented, ok := parseBearerToken(r.Header.Get("Authorization"))
			if !ok || !isValidLeanToken(token, expectedHash, presented) {
				m.writeLeanUnauthorized(w)

				return
			}

			ctx := WithRoles(r.Context(), []string{domain.AdminRole})
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// isValidLeanToken compares SHA-256 digests so token length does not leak; an empty configured token never matches.
func isValidLeanToken(configured string, expectedHash [sha256.Size]byte, presented string) bool {
	if configured == "" {
		return false
	}

	presentedHash := sha256.Sum256([]byte(presented))

	return subtle.ConstantTimeCompare(expectedHash[:], presentedHash[:]) == 1
}

func parseBearerToken(header string) (string, bool) {
	if !strings.HasPrefix(header, bearerPrefix) {
		return "", false
	}

	return strings.TrimPrefix(header, bearerPrefix), true
}

func (m *Middleware) writeLeanUnauthorized(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusUnauthorized)
	if err := json.NewEncoder(w).Encode(leanAuthErrorResponse{Message: "Invalid or missing bearer token"}); err != nil {
		m.logger.Error("failed to respond with 401 from lean auth middleware", "error", err)
	}
}
