package common

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"

	validation "github.com/go-ozzo/ozzo-validation"
	"github.com/go-ozzo/ozzo-validation/is"
)

type (
	OauthConfig struct {
		ClientId     string
		ClientSecret string
	}

	Oauth struct {
		Google OauthConfig
	}

	Database struct {
		URL string
	}

	Redirect struct {
		Home               string
		SignIn             string
		GoogleAuthCallback string
	}

	AdminUser struct {
		Email string
	}

	// Telemetry holds per-signal OTLP endpoint URLs. Each is a full URL
	// (e.g. http://localhost:4318/v1/traces); an empty value disables that signal.
	Telemetry struct {
		TracesEndpoint  string
		MetricsEndpoint string
		LogsEndpoint    string
	}

	// Smtp is the mail server the host sends connector emails through. An empty Host disables sending.
	Smtp struct {
		Host     string
		Port     string
		Username string
		Password string
		From     string
	}

	AppConfig struct {
		AdminUser AdminUser
		Port      string
		HostUrl   string
		Oauth     Oauth
		Database  Database
		Redirect  Redirect
		Smtp      Smtp
		Telemetry Telemetry
	}
)

type (
	EnvField[T any] struct {
		envKey       string
		defaultValue T
		value        T
		// This description will be used to inform the users on why this is required and other details
		description string
		required    bool
		rules       []validation.Rule
	}

	// EnvVar describes one env var that core reads, for the `open-iga env` command.
	EnvVar struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		Required    bool   `json:"required"`
		Default     string `json:"default,omitempty"`
	}

	ConfigFromEnv struct {
		AdminUserEmail, Port, HostUrl, GoogleOauthClientId, GoogleOauthClientSecret, DatabaseUrl *EnvField[any]
		OtelTracesEndpoint, OtelMetricsEndpoint, OtelLogsEndpoint                                *EnvField[any]
		SmtpHost, SmtpPort, SmtpUsername, SmtpPassword, SmtpFrom                                 *EnvField[any]
	}
)

func (e *EnvField[T]) IsRequired() *EnvField[T] {
	e.required = true
	e.rules = append(e.rules, validation.Required)
	return e
}

func (e *EnvField[T]) WithDefault(val T) *EnvField[T] {
	e.defaultValue = val
	return e
}

func (e *EnvField[T]) WithDescription(desc string) *EnvField[T] {
	e.description = desc
	return e
}

func (e *EnvField[T]) WithValidationRules(rules ...validation.Rule) *EnvField[T] {
	e.rules = append(e.rules, rules...)
	return e
}

func (e *EnvField[T]) Validate() error {
	var valueToParse any

	raw, ok := os.LookupEnv(e.envKey)
	if !ok {
		valueToParse = e.defaultValue
	} else {
		valueToParse = raw
	}

	err := validation.Validate(valueToParse, e.rules...)
	if err != nil {
		return fmt.Errorf("%s: %v. Details: %s", e.envKey, err, e.description)
	}

	e.value = valueToParse.(T)
	return nil
}

func Var[T any](key string) *EnvField[T] {
	return &EnvField[T]{envKey: key}
}

var (
	AdminUserEmail          = Var[any]("ADMIN_USER_EMAIL").WithDefault("").WithDescription("Admin user email. This is required during the first run").WithValidationRules(is.Email)
	Port                    = Var[any]("PORT").WithDefault("8080").WithDescription("Port to listen on").WithValidationRules(is.Port).IsRequired()
	HostUrl                 = Var[any]("HOST_URL").WithDescription("URL at which this server is running. This is used for Oauth callback").WithValidationRules(is.URL).IsRequired()
	GoogleOauthClientId     = Var[any]("GOOGLE_OAUTH_CLIENT_ID").WithDescription("Google Client ID for Oauth2 flow").IsRequired()
	GoogleOauthClientSecret = Var[any]("GOOGLE_OAUTH_CLIENT_SECRET").WithDescription("Google Client Secret for Oauth2 flow").IsRequired()
	DatabaseUrl             = Var[any]("DATABASE_URL").WithDescription("PostgreSQL connection string").IsRequired()
	OtelTracesEndpoint      = Var[any]("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT").WithDefault("").WithDescription("OTLP traces endpoint URL; empty disables tracing").WithValidationRules(is.URL)
	OtelMetricsEndpoint     = Var[any]("OTEL_EXPORTER_OTLP_METRICS_ENDPOINT").WithDefault("").WithDescription("OTLP metrics endpoint URL; empty disables metrics").WithValidationRules(is.URL)
	OtelLogsEndpoint        = Var[any]("OTEL_EXPORTER_OTLP_LOGS_ENDPOINT").WithDefault("").WithDescription("OTLP logs endpoint URL; empty disables log export").WithValidationRules(is.URL)
	SmtpHost                = Var[any]("SMTP_HOST").WithDefault("").WithDescription("SMTP server host for connector emails; empty disables sending; not required: no connector operation sends an email for now").WithValidationRules(is.Host)
	SmtpPort                = Var[any]("SMTP_PORT").WithDefault("587").WithDescription("SMTP server port (STARTTLS); not required: no connector operation sends an email for now").WithValidationRules(is.Port)
	SmtpUsername            = Var[any]("SMTP_USERNAME").WithDefault("").WithDescription("SMTP username; empty skips authentication; not required: no connector operation sends an email for now")
	SmtpPassword            = Var[any]("SMTP_PASSWORD").WithDefault("").WithDescription("SMTP password; not required: no connector operation sends an email for now")
	SmtpFrom                = Var[any]("SMTP_FROM").WithDefault("").WithDescription("Sender address of connector emails; required when SMTP_HOST is set; not required: no connector operation sends an email for now").WithValidationRules(is.Email, validation.By(requireWhenSmtpHostSet))

	configFromEnv = ConfigFromEnv{AdminUserEmail, Port, HostUrl, GoogleOauthClientId, GoogleOauthClientSecret, DatabaseUrl, OtelTracesEndpoint, OtelMetricsEndpoint, OtelLogsEndpoint, SmtpHost, SmtpPort, SmtpUsername, SmtpPassword, SmtpFrom}
)

// requireWhenSmtpHostSet rejects an empty value when SMTP_HOST is set. An empty SMTP_HOST disables sending.
func requireWhenSmtpHostSet(value any) error {
	if os.Getenv("SMTP_HOST") == "" {
		return nil
	}

	if err := validation.Validate(value, validation.Required); err != nil {
		return fmt.Errorf("required when SMTP_HOST is set: %w", err)
	}

	return nil
}

// IsAppEnvKey reports whether name is an env var owned by the application itself. Connector
// config must not use these names, or the connector would be handed the app's secrets.
func IsAppEnvKey(name string) bool {
	for _, value := range StructToMap(configFromEnv) {
		if value.(*EnvField[any]).envKey == name {
			return true
		}
	}
	return false
}

// ListEnvVars returns the env vars core reads, sorted by name.
func ListEnvVars() []EnvVar {
	envFields := StructToMap(configFromEnv)
	envVars := make([]EnvVar, 0, len(envFields))
	for _, value := range envFields {
		envVars = append(envVars, value.(*EnvField[any]).toEnvVar())
	}

	slices.SortFunc(envVars, func(left, right EnvVar) int { return strings.Compare(left.Name, right.Name) })

	return envVars
}

func (e *EnvField[T]) toEnvVar() EnvVar {
	defaultValue := ""
	if any(e.defaultValue) != nil {
		defaultValue = fmt.Sprint(e.defaultValue)
	}

	return EnvVar{Name: e.envKey, Description: e.description, Required: e.required, Default: defaultValue}
}

func validateEnv() (*ConfigFromEnv, error) {
	var validationError error

	envFields := StructToMap(configFromEnv)
	for _, fieldName := range slices.Sorted(maps.Keys(envFields)) {
		envField := envFields[fieldName].(*EnvField[any])
		if err := envField.Validate(); err != nil {
			validationError = errors.Join(validationError, err)
		}
	}

	if validationError != nil {
		return nil, validationError
	}

	return &configFromEnv, nil
}

func NewAppConfig() (*AppConfig, error) {
	validatedEnv, err := validateEnv()
	if err != nil {
		return nil, err
	}

	return &AppConfig{
		AdminUser: AdminUser{
			Email: validatedEnv.AdminUserEmail.value.(string),
		},
		Port:    ":" + validatedEnv.Port.value.(string),
		HostUrl: validatedEnv.HostUrl.value.(string),
		Oauth: Oauth{
			Google: OauthConfig{
				ClientId:     validatedEnv.GoogleOauthClientId.value.(string),
				ClientSecret: validatedEnv.GoogleOauthClientSecret.value.(string),
			},
		},
		Database: Database{
			URL: validatedEnv.DatabaseUrl.value.(string),
		},
		Redirect: Redirect{
			Home:               "/",
			SignIn:             "/auth/sign-in",
			GoogleAuthCallback: "/auth/google/callback",
		},
		Smtp: Smtp{
			Host:     validatedEnv.SmtpHost.value.(string),
			Port:     validatedEnv.SmtpPort.value.(string),
			Username: validatedEnv.SmtpUsername.value.(string),
			Password: validatedEnv.SmtpPassword.value.(string),
			From:     validatedEnv.SmtpFrom.value.(string),
		},
		Telemetry: Telemetry{
			TracesEndpoint:  validatedEnv.OtelTracesEndpoint.value.(string),
			MetricsEndpoint: validatedEnv.OtelMetricsEndpoint.value.(string),
			LogsEndpoint:    validatedEnv.OtelLogsEndpoint.value.(string),
		},
	}, nil
}
