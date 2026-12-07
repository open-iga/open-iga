package domain

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCredentialsEmail_ToEmail(t *testing.T) {
	credentials := CredentialsEmail{
		Reason: "onboarded", System: "AWS", LoginURL: "https://123.signin.aws.amazon.com/console",
		Username: "ada", Password: "S3cret!pw", PasswordChangeRequired: true,
	}

	t.Run("tells a new user their credentials and to change the password", func(t *testing.T) {
		email, err := credentials.ToEmail("ada@example.com")

		require.NoError(t, err)
		assert.Equal(t, "ada@example.com", email.To)
		assert.Equal(t, "Your AWS account is ready", email.Subject)
		assert.Contains(t, email.Body, "Sign-in URL: https://123.signin.aws.amazon.com/console\nUsername: ada\nPassword: S3cret!pw")
		assert.Contains(t, email.Body, "You must set a new password")
	})

	t.Run("tells a re-enabled user their credentials without a password change", func(t *testing.T) {
		reenabled := credentials
		reenabled.Reason = "reenabled"
		reenabled.PasswordChangeRequired = false

		email, err := reenabled.ToEmail("ada@example.com")

		require.NoError(t, err)
		assert.Equal(t, "Your AWS account is enabled again", email.Subject)
		assert.Contains(t, email.Body, "Your AWS account is enabled again.")
		assert.Contains(t, email.Body, "Password: S3cret!pw")
		assert.NotContains(t, email.Body, "You must set a new password")
	})
}
