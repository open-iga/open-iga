package wasm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	extism "github.com/extism/go-sdk"
	"github.com/open-iga/core/internal/domain"
)

// sendEmail host function results, as the connector SDK expects them.
const (
	emailSent   uint64 = 0
	emailFailed uint64 = 1
)

// handleSendEmail reads the payload from guest memory and sends the email. The connector does not
// check the result code, so a failure is logged here.
func (c *ConnectorRuntime) handleSendEmail(ctx context.Context, cp *extism.CurrentPlugin, payloadOffset uint64) uint64 {
	raw, err := cp.ReadBytes(payloadOffset)
	if err == nil {
		err = c.sendEmail(ctx, raw)
	}

	if err != nil {
		c.logger.Error("connector sendEmail failed", "err", err)
		return emailFailed
	}

	return emailSent
}

// sendEmail renders the payload and sends it to the identity of the invocation.
// TODO: no operation has an identity since onboarding was removed as it's not part of alpha, so this always fails; fix it when OperationRef gets IdentityId back.
func (c *ConnectorRuntime) sendEmail(ctx context.Context, raw []byte) error {
	recipient := emailRecipientFrom(ctx)
	if recipient == "" {
		return errors.New("the operation has no identity email to send")
	}

	payload, err := parseCredentialsEmail(raw)
	if err != nil {
		return err
	}

	email, err := payload.ToEmail(recipient)
	if err != nil {
		return fmt.Errorf("build credentials email: %w", err)
	}

	if err := c.emailSender.Send(ctx, email); err != nil {
		return fmt.Errorf("send credentials email: %w", err)
	}

	return nil
}

func parseCredentialsEmail(raw []byte) (domain.CredentialsEmail, error) {
	var payload domain.CredentialsEmail
	if err := json.Unmarshal(raw, &payload); err != nil {
		return payload, fmt.Errorf("invalid payload json: %w", err)
	}

	return payload, nil
}
