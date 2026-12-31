package domain

import (
	"fmt"
	"os"
	"regexp"
	"strings"

	"github.com/open-iga/core/internal/common"
)

// connectorScopedEnv resolves connector configuration and endpoint templates from process environment variables.
type connectorScopedEnv struct{}

// ResolvedEndpoint is a spec endpoint with its {{VAR}} placeholders substituted.
type ResolvedEndpoint struct {
	Method string
	URL    string
}

type resolvedEnvVar struct {
	value        string
	sourceEnvVar string
	found        bool
	scoped       bool
}

// endpointVar matches a valid `{{VAR}}` placeholder in an endpoint URL (e.g. https://sts.{{AWS_REGION}}...).
var endpointVar = regexp.MustCompile(`{{\s*([A-Za-z0-9_]+)\s*}}`)

// NormalizeTenantEnvSuffix converts a tenant external id to an env var suffix: uppercased with non-[A-Z0-9] replaced by "_".
func NormalizeTenantEnvSuffix(externalId string) string {
	var builder strings.Builder
	builder.Grow(len(externalId))
	for _, r := range strings.ToUpper(externalId) {
		if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			builder.WriteRune(r)
		} else {
			builder.WriteByte('_')
		}
	}

	return builder.String()
}

// ToTenantEnvName returns the tenant-scoped env var name "<VAR>__<TENANT>".
func ToTenantEnvName(configName string, externalId string) string {
	return configName + "__" + NormalizeTenantEnvSuffix(externalId)
}

// checkValidConfigName rejects "__" and trailing "_" so tenant-scoped "<VAR>__<TENANT>" names stay unambiguous.
func checkValidConfigName(value any) error {
	if name, _ := value.(string); strings.Contains(name, "__") || strings.HasSuffix(name, "_") {
		return fmt.Errorf("%q cannot contain \"__\" or end with \"_\"", name)
	}

	return nil
}

// notAppEnvKey keeps connector config separate from the application's own env vars.
func notAppEnvKey(value any) error {
	if name, _ := value.(string); common.IsAppEnvKey(name) {
		return fmt.Errorf("%q is reserved for the application config", name)
	}

	return nil
}

func validateOperationEndpointVars(opKey string, endpoints []Endpoint, declared map[string]bool) []error {
	var errs []error
	for _, endpoint := range endpoints {
		errs = append(errs, validateEndpointPlaceholders(opKey, endpoint.URL, declared)...)
	}

	return errs
}

func validateEndpointPlaceholders(opKey string, rawURL string, declared map[string]bool) []error {
	var errs []error
	for cursor := 0; cursor < len(rawURL); {
		openOffset := strings.Index(rawURL[cursor:], "{{")
		closeOffset := strings.Index(rawURL[cursor:], "}}")
		if closeOffset != -1 && (openOffset == -1 || closeOffset < openOffset) {
			errs = append(errs, fmt.Errorf("operation %s endpoint %q has invalid placeholder %q: use only letters, digits, and underscores", opKey, rawURL, "}}"))
			cursor += closeOffset + 2
			continue
		}

		if openOffset == -1 {
			break
		}

		start := cursor + openOffset
		nextCursor, err := validateSinglePlaceholder(opKey, rawURL, start, declared)
		if err != nil {
			errs = append(errs, err)
		}

		cursor = nextCursor
	}

	return errs
}

func validateSinglePlaceholder(opKey string, rawURL string, start int, declared map[string]bool) (int, error) {
	endOffset := strings.Index(rawURL[start+2:], "}}")
	if endOffset == -1 {
		return len(rawURL), fmt.Errorf("operation %s endpoint %q has invalid placeholder %q: use only letters, digits, and underscores", opKey, rawURL, rawURL[start:])
	}

	end := start + 2 + endOffset + 2
	for end < len(rawURL) && rawURL[end] == '}' {
		end++
	}

	token := rawURL[start:end]
	match := endpointVar.FindStringSubmatch(token)
	if match == nil || match[0] != token {
		return end, fmt.Errorf("operation %s endpoint %q has invalid placeholder %q: use only letters, digits, and underscores", opKey, rawURL, token)
	}

	varName := match[1]
	if !declared[varName] {
		return end, fmt.Errorf("operation %s endpoint %q references undeclared config %q", opKey, rawURL, varName)
	}

	return end, nil
}

func getMissingRequiredReason(configName string, externalId string, resolved resolvedEnvVar) string {
	if resolved.found && resolved.value != "" {
		return ""
	}

	if externalId == "" {
		return configName
	}

	scopedName := ToTenantEnvName(configName, externalId)
	if resolved.scoped {
		return fmt.Sprintf("%s is empty: set a value or remove it", scopedName)
	}

	return fmt.Sprintf("%s (or %s for all tenants)", scopedName, configName)
}

// resolveVar looks up <VAR>__<TENANT> first, then falls back to <VAR> when the scoped variable is unset.
// The unscoped fallback is for shared config across all tenants (for example AWS_REGION); an empty scoped var never falls back.
func (e connectorScopedEnv) resolveVar(configName string, externalId string) resolvedEnvVar {
	if externalId != "" {
		scopedName := ToTenantEnvName(configName, externalId)
		if value, ok := os.LookupEnv(scopedName); ok {
			return resolvedEnvVar{value: value, sourceEnvVar: scopedName, found: true, scoped: true}
		}
	}

	if value, ok := os.LookupEnv(configName); ok {
		return resolvedEnvVar{value: value, sourceEnvVar: configName, found: true, scoped: false}
	}

	return resolvedEnvVar{value: "", sourceEnvVar: "", found: false, scoped: false}
}

func (e connectorScopedEnv) listMissingForTenant(required []string, externalId string) []string {
	var missing []string
	for _, name := range required {
		resolved := e.resolveVar(name, externalId)
		if reason := getMissingRequiredReason(name, externalId, resolved); reason != "" {
			missing = append(missing, reason)
		}
	}

	return missing
}

func (e connectorScopedEnv) substituteEndpointURL(rawURL string, externalId string) (string, error) {
	resolvedURL := rawURL
	for _, match := range endpointVar.FindAllStringSubmatch(rawURL, -1) {
		placeholder, name := match[0], match[1]
		resolved := e.resolveVar(name, externalId)
		if reason := getMissingRequiredReason(name, externalId, resolved); reason != "" {
			return "", fmt.Errorf("%w: endpoint %q requires %s", ErrMissingRequiredEnvVars, rawURL, reason)
		}

		resolvedURL = strings.ReplaceAll(resolvedURL, placeholder, resolved.value)
	}

	return resolvedURL, nil
}

// MissingRequired returns the names from required that are unset or empty.
// It always returns a non-nil slice so callers can serialize it directly.
func (e connectorScopedEnv) MissingRequired(required []string) []string {
	missing := make([]string, 0)
	for _, name := range required {
		if resolved := e.resolveVar(name, ""); !resolved.found || resolved.value == "" {
			missing = append(missing, name)
		}
	}

	return missing
}

// CheckRequired validates every required name for each tenant external id, wrapping ErrMissingRequiredEnvVars on failure.
func (e connectorScopedEnv) CheckRequired(required []string, externalIds []string) error {
	if len(required) == 0 {
		return nil
	}

	var lines []string
	for _, externalId := range externalIds {
		if missing := e.listMissingForTenant(required, externalId); len(missing) > 0 {
			lines = append(lines, fmt.Sprintf("  tenant %q: %s", externalId, strings.Join(missing, ", ")))
		}
	}

	if len(lines) > 0 {
		return fmt.Errorf("%w:\n%s", ErrMissingRequiredEnvVars, strings.Join(lines, "\n"))
	}

	return nil
}

// ListSources returns a map of configName -> resolvedEnvVarName (never values) for configs found for externalId.
func (e connectorScopedEnv) ListSources(configs []Config, externalId string) map[string]string {
	sources := map[string]string{}
	for _, cfg := range configs {
		if _, already := sources[cfg.Name]; already {
			continue
		}

		if resolved := e.resolveVar(cfg.Name, externalId); resolved.found {
			sources[cfg.Name] = resolved.sourceEnvVar
		}
	}

	return sources
}

// ResolveConfig resolves configs for externalId, failing if any required config is missing or empty.
func (e connectorScopedEnv) ResolveConfig(configs []Config, externalId string) (map[string]string, error) {
	config := map[string]string{}
	var missing []string
	for _, cfg := range configs {
		resolved := e.resolveVar(cfg.Name, externalId)
		if cfg.Required != nil && *cfg.Required {
			if reason := getMissingRequiredReason(cfg.Name, externalId, resolved); reason != "" {
				missing = append(missing, reason)
				continue
			}
		}

		if resolved.found {
			config[cfg.Name] = resolved.value
		}
	}

	if len(missing) > 0 {
		return nil, fmt.Errorf("%w: %s", ErrMissingRequiredEnvVars, strings.Join(missing, ", "))
	}

	return config, nil
}

// ResolveEndpoints substitutes {{VAR}} placeholders in endpoints for externalId.
func (e connectorScopedEnv) ResolveEndpoints(endpoints []Endpoint, externalId string) ([]ResolvedEndpoint, error) {
	resolved := make([]ResolvedEndpoint, 0, len(endpoints))
	for _, endpoint := range endpoints {
		url, err := e.substituteEndpointURL(endpoint.URL, externalId)
		if err != nil {
			return nil, err
		}

		resolved = append(resolved, ResolvedEndpoint{Method: strings.ToUpper(endpoint.Method), URL: url})
	}

	return resolved, nil
}
