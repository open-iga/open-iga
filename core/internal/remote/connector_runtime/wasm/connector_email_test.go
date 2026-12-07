package wasm

import (
	"context"
	"testing"

	"github.com/open-iga/core/internal/domain"
	"github.com/open-iga/core/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type recordingEmailSender struct {
	sent []*domain.Email
}

func (r *recordingEmailSender) Send(_ context.Context, email *domain.Email) error {
	r.sent = append(r.sent, email)
	return nil
}

// emailingConnectorWasm is a minimal connector whose `dispatch` calls sendEmail with its own input.
var emailingConnectorWasm = []byte{
	0x00, 0x61, 0x73, 0x6d, 0x01, 0x00, 0x00, 0x00, // magic, version
	// types: 0 () -> i64, 1 (i64) -> i64, 2 () -> i32
	0x01, 0x0e, 0x03, 0x60, 0x00, 0x01, 0x7e, 0x60, 0x01, 0x7e, 0x01, 0x7e, 0x60, 0x00, 0x01, 0x7f,
	// imports: extism:host/env input_offset (type 0), extism:host/user sendEmail (type 1)
	0x02, 0x3d, 0x02,
	0x0f, 'e', 'x', 't', 'i', 's', 'm', ':', 'h', 'o', 's', 't', '/', 'e', 'n', 'v',
	0x0c, 'i', 'n', 'p', 'u', 't', '_', 'o', 'f', 'f', 's', 'e', 't', 0x00, 0x00,
	0x10, 'e', 'x', 't', 'i', 's', 'm', ':', 'h', 'o', 's', 't', '/', 'u', 's', 'e', 'r',
	0x09, 's', 'e', 'n', 'd', 'E', 'm', 'a', 'i', 'l', 0x00, 0x01,
	// functions: dispatch has type 2
	0x03, 0x02, 0x01, 0x02,
	// exports: dispatch = function 2
	0x07, 0x0c, 0x01, 0x08, 'd', 'i', 's', 'p', 'a', 't', 'c', 'h', 0x00, 0x02,
	// code: drop(sendEmail(input_offset())); return 0
	0x0a, 0x0b, 0x01, 0x09, 0x00, 0x10, 0x00, 0x10, 0x01, 0x1a, 0x41, 0x00, 0x0b,
}

// executeEmailingConnector runs a create on the emailing connector and returns the emails it sent.
func executeEmailingConnector(t *testing.T, recipient string) []*domain.Email {
	t.Helper()
	rt, url := tlsServe(t, emailingConnectorWasm)
	sender := &recordingEmailSender{}
	rt.emailSender = sender
	hash := sha256Hex(emailingConnectorWasm)
	spec := &domain.ConnectorSpec{AllowedDomains: []string{}, Actions: map[string]domain.AccountActions{"user": {Create: &domain.Operation{}}}}
	rt.CompileConnector(context.Background(), url, hash, spec)

	_, err := rt.Execute(context.Background(), url, hash, domain.ConnectorInvocation{
		Kind: domain.AccountActionKind, ManagedResource: "user", Type: "create", Input: []byte(`{}`), EmailRecipient: recipient,
	})
	require.NoError(t, err)

	return sender.sent
}

func TestConnectorRuntime_SendsConnectorEmail(t *testing.T) {
	t.Run("sends the connector's email to the identity of the operation", func(t *testing.T) {
		sent := executeEmailingConnector(t, "ada@example.com")

		require.Len(t, sent, 1)
		assert.Equal(t, "ada@example.com", sent[0].To)
	})

	t.Run("sends nothing when the operation has no identity email", func(t *testing.T) {
		assert.Empty(t, executeEmailingConnector(t, ""))
	})

	t.Run("sends the credentials from the connector SDK payload", func(t *testing.T) {
		sender := &recordingEmailSender{}
		rt := NewConnectorRuntime(testutil.NewTestLogger(), sender)
		payload := `{"template":"credentials","reason":"onboarded","system":"AWS","loginUrl":"https://123.signin.aws.amazon.com/console",` +
			`"username":"ada","password":"S3cret!pw","passwordChangeRequired":true}`

		require.NoError(t, rt.sendEmail(withEmailRecipient(context.Background(), "ada@example.com"), []byte(payload)))

		require.Len(t, sender.sent, 1)
		assert.Contains(t, sender.sent[0].Body, "Sign-in URL: https://123.signin.aws.amazon.com/console\nUsername: ada\nPassword: S3cret!pw")
		assert.Contains(t, sender.sent[0].Body, "You must set a new password")
	})

	t.Run("sends nothing when the payload is not JSON", func(t *testing.T) {
		sender := &recordingEmailSender{}
		rt := NewConnectorRuntime(testutil.NewTestLogger(), sender)

		assert.Error(t, rt.sendEmail(withEmailRecipient(context.Background(), "ada@example.com"), []byte(`not json`)))
		assert.Empty(t, sender.sent)
	})
}
