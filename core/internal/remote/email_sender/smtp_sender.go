package email_sender

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"time"

	"github.com/open-iga/core/internal/common"
	"github.com/open-iga/core/internal/contract"
	"github.com/open-iga/core/internal/domain"
)

// smtpTimeout caps one whole delivery: dial, TLS, auth and data.
const smtpTimeout = 30 * time.Second

type SmtpEmailSender struct {
	config common.Smtp
}

var _ contract.EmailSender = (*SmtpEmailSender)(nil)

func NewSmtpEmailSender(config common.Smtp) *SmtpEmailSender {
	return &SmtpEmailSender{config: config}
}

// Send delivers the email over SMTP. It requires STARTTLS, except to a server on localhost.
func (s *SmtpEmailSender) Send(ctx context.Context, email *domain.Email) error {
	if s.config.Host == "" || s.config.From == "" {
		return fmt.Errorf("send email: %w: set SMTP_HOST and SMTP_FROM", domain.ErrEmailNotConfigured)
	}

	from, err := mail.ParseAddress(s.config.From)
	if err != nil {
		return fmt.Errorf("send email: invalid SMTP_FROM: %w", err)
	}

	to, err := mail.ParseAddress(email.To)
	if err != nil {
		return fmt.Errorf("send email: invalid recipient: %w", err)
	}

	message, err := buildMessage(from, to, email, time.Now())
	if err != nil {
		return err
	}

	return s.deliver(ctx, from.Address, to.Address, message)
}

func (s *SmtpEmailSender) deliver(ctx context.Context, from string, to string, message []byte) error {
	ctx, cancel := context.WithTimeout(ctx, smtpTimeout)
	defer cancel()

	client, err := s.connect(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = client.Close() }()

	if err := s.authenticate(client); err != nil {
		return err
	}

	if err := writeMessage(client, from, to, message); err != nil {
		return err
	}

	// The server accepted the email when the data closed, so a QUIT failure does not mean it was not sent.
	_ = client.Quit()

	return nil
}

// connect dials the server and starts TLS. A deadline on the connection bounds every later SMTP command.
func (s *SmtpEmailSender) connect(ctx context.Context) (*smtp.Client, error) {
	dialer := net.Dialer{}
	conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(s.config.Host, s.config.Port))
	if err != nil {
		return nil, fmt.Errorf("send email: dial %s: %w", s.config.Host, err)
	}

	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}

	client, err := smtp.NewClient(conn, s.config.Host)
	if err != nil {
		_ = conn.Close()

		return nil, fmt.Errorf("send email: greet %s: %w", s.config.Host, err)
	}

	if err := s.startTLS(client); err != nil {
		_ = client.Close()

		return nil, err
	}

	return client, nil
}

func (s *SmtpEmailSender) startTLS(client *smtp.Client) error {
	if supported, _ := client.Extension("STARTTLS"); !supported {
		if isLocalhost(s.config.Host) {
			return nil
		}

		// Fail, do not warn: the email holds a password, and an attacker in the middle can strip STARTTLS to force plain text.
		return fmt.Errorf("send email: %s does not support STARTTLS", s.config.Host)
	}

	if err := client.StartTLS(&tls.Config{ServerName: s.config.Host, MinVersion: tls.VersionTLS12}); err != nil {
		return fmt.Errorf("send email: starttls: %w", err)
	}

	return nil
}

// authenticate skips authentication when no username is set. PlainAuth refuses to send the password without TLS.
func (s *SmtpEmailSender) authenticate(client *smtp.Client) error {
	if s.config.Username == "" {
		return nil
	}

	if err := client.Auth(smtp.PlainAuth("", s.config.Username, s.config.Password, s.config.Host)); err != nil {
		return fmt.Errorf("send email: auth: %w", err)
	}

	return nil
}

func writeMessage(client *smtp.Client, from string, to string, message []byte) error {
	if err := client.Mail(from); err != nil {
		return fmt.Errorf("send email: mail from: %w", err)
	}

	if err := client.Rcpt(to); err != nil {
		return fmt.Errorf("send email: rcpt to: %w", err)
	}

	writer, err := client.Data()
	if err != nil {
		return fmt.Errorf("send email: data: %w", err)
	}

	if _, err := writer.Write(message); err != nil {
		_ = writer.Close()

		return fmt.Errorf("send email: write: %w", err)
	}

	if err := writer.Close(); err != nil {
		return fmt.Errorf("send email: end data: %w", err)
	}

	return nil
}

// buildMessage renders the headers and a quoted-printable UTF-8 body with CRLF line ends.
func buildMessage(from *mail.Address, to *mail.Address, email *domain.Email, sentAt time.Time) ([]byte, error) {
	var message bytes.Buffer
	headers := [][2]string{
		{"From", from.String()},
		{"To", to.String()},
		{"Subject", mime.QEncoding.Encode("utf-8", email.Subject)},
		{"Date", sentAt.Format(time.RFC1123Z)},
		{"MIME-Version", "1.0"},
		{"Content-Type", "text/plain; charset=UTF-8"},
		{"Content-Transfer-Encoding", "quoted-printable"},
	}
	for _, header := range headers {
		fmt.Fprintf(&message, "%s: %s\r\n", header[0], header[1])
	}
	message.WriteString("\r\n")

	body := quotedprintable.NewWriter(&message)
	_, writeErr := body.Write([]byte(email.Body))
	if err := errors.Join(writeErr, body.Close()); err != nil {
		return nil, fmt.Errorf("send email: encode body: %w", err)
	}

	return message.Bytes(), nil
}

func isLocalhost(host string) bool {
	return host == "localhost" || host == "127.0.0.1" || host == "::1"
}
