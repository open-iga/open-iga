package domain

import (
	_ "embed"
	"errors"
	"fmt"
	"strings"
	"text/template"
)

var ErrEmailNotConfigured = errors.New("email sending is not configured")

// Email is a rendered plain-text message to one recipient.
type Email struct {
	To      string
	Subject string
	Body    string
}

const reasonReenabled = "reenabled"

//go:embed templates/credentials_email.tmpl
var credentialsEmailTemplateText string

// credentialsEmailTemplate defines the "subject" and "body" of the credentials email.
var credentialsEmailTemplate = template.Must(template.New("credentials").Parse(credentialsEmailTemplateText))

// CredentialsEmail is the sendEmail payload of the connector SDK (email.schema.ts). Core trusts
// the SDK's validation of it (see trade-offs.md). `template` is always "credentials", so it is not read.
type CredentialsEmail struct {
	Reason                 string `json:"reason"`
	System                 string `json:"system"`
	LoginURL               string `json:"loginUrl"`
	Username               string `json:"username"`
	Password               string `json:"password"`
	PasswordChangeRequired bool   `json:"passwordChangeRequired"`
}

// IsReEnabled is called by the template.
func (c CredentialsEmail) IsReEnabled() bool {
	return c.Reason == reasonReenabled
}

// ToEmail renders the fixed credentials template. The connector supplies only the values.
func (c CredentialsEmail) ToEmail(recipient string) (*Email, error) {
	subject, err := c.render("subject")
	if err != nil {
		return nil, err
	}

	body, err := c.render("body")
	if err != nil {
		return nil, err
	}

	return &Email{To: recipient, Subject: subject, Body: body}, nil
}

func (c CredentialsEmail) render(name string) (string, error) {
	var rendered strings.Builder
	if err := credentialsEmailTemplate.ExecuteTemplate(&rendered, name, c); err != nil {
		return "", fmt.Errorf("render credentials email %s: %w", name, err)
	}

	return rendered.String(), nil
}
