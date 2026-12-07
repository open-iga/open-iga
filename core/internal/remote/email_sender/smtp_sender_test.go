package email_sender

import (
	"bufio"
	"context"
	"net"
	"strings"
	"testing"

	"github.com/open-iga/core/internal/common"
	"github.com/open-iga/core/internal/domain"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// smtpSession is what the fake server received in one session.
type smtpSession struct {
	commands []string
	data     string
}

// serveFakeSmtp accepts one SMTP session without STARTTLS on the given loopback IP and returns its port.
func serveFakeSmtp(t *testing.T, ip string) (port string, received chan smtpSession) {
	t.Helper()
	listener, err := net.Listen("tcp", net.JoinHostPort(ip, "0"))
	if err != nil {
		t.Skipf("cannot listen on %s: %v", ip, err)
	}
	t.Cleanup(func() { _ = listener.Close() })

	received = make(chan smtpSession, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()

		var session smtpSession
		defer func() { received <- session }()
		reader := bufio.NewReader(conn)
		reply := func(line string) { _, _ = conn.Write([]byte(line + "\r\n")) }
		reply("220 fake")
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				return
			}
			command := strings.TrimSpace(line)
			session.commands = append(session.commands, command)

			switch verb := strings.ToUpper(strings.Fields(command + " ")[0]); verb {
			case "EHLO":
				reply("250-fake")
				reply("250 AUTH PLAIN")
			case "AUTH":
				reply("235 ok")
			case "DATA":
				reply("354 go on")
				session.data = readData(reader)
				reply("250 ok")
			case "QUIT":
				reply("221 bye")
				return
			default:
				reply("250 ok")
			}
		}
	}()

	_, port, err = net.SplitHostPort(listener.Addr().String())
	require.NoError(t, err)

	return port, received
}

func readData(reader *bufio.Reader) string {
	var data strings.Builder
	for {
		line, err := reader.ReadString('\n')
		if err != nil || line == ".\r\n" {
			return data.String()
		}
		data.WriteString(line)
	}
}

var email = &domain.Email{To: "ada@example.com", Subject: "Your AWS account is ready", Body: "Password: pw\n"}

func TestSmtpEmailSender_Send(t *testing.T) {
	t.Run("delivers the email to the recipient", func(t *testing.T) {
		port, received := serveFakeSmtp(t, "127.0.0.1")
		sender := NewSmtpEmailSender(common.Smtp{Host: "127.0.0.1", Port: port, From: "iga@example.com"})

		require.NoError(t, sender.Send(context.Background(), email))

		session := <-received
		assert.Contains(t, session.commands, "MAIL FROM:<iga@example.com>")
		assert.Contains(t, session.commands, "RCPT TO:<ada@example.com>")
		assert.Contains(t, session.data, "To: <ada@example.com>\r\n")
		assert.Contains(t, session.data, "Subject: Your AWS account is ready\r\n")
		assert.Contains(t, session.data, "Password: pw\r\n")
	})

	t.Run("signs in when a username is set", func(t *testing.T) {
		port, received := serveFakeSmtp(t, "127.0.0.1")
		sender := NewSmtpEmailSender(common.Smtp{Host: "127.0.0.1", Port: port, From: "iga@example.com", Username: "iga", Password: "secret"})

		require.NoError(t, sender.Send(context.Background(), email))

		// AUTH PLAIN sends base64("\x00iga\x00secret").
		assert.Contains(t, (<-received).commands, "AUTH PLAIN AGlnYQBzZWNyZXQ=")
	})

	t.Run("refuses to send to a remote server without STARTTLS", func(t *testing.T) {
		// 127.0.0.2 is not one of the localhost names, so the sender treats it as remote.
		port, received := serveFakeSmtp(t, "127.0.0.2")
		sender := NewSmtpEmailSender(common.Smtp{Host: "127.0.0.2", Port: port, From: "iga@example.com"})

		assert.ErrorContains(t, sender.Send(context.Background(), email), "does not support STARTTLS")
		assert.NotContains(t, (<-received).data, "Password")
	})

	t.Run("fails when no mail server is configured", func(t *testing.T) {
		err := NewSmtpEmailSender(common.Smtp{}).Send(context.Background(), email)

		assert.ErrorIs(t, err, domain.ErrEmailNotConfigured)
	})
}
