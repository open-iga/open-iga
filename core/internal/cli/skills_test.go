package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSkillsCommand(t *testing.T) {
	skillsDir := filepath.Join("..", "..", "..", "skills")

	t.Run("lists every skill of the repository", func(t *testing.T) {
		index, stderr, err := executeCommand(t, buildTestRootCommand(), "skills")
		require.NoError(t, err, stderr)

		stdout, stderr, err := executeCommand(t, buildTestRootCommand(), "skills", "--json")
		require.NoError(t, err, stderr)

		var result skillsIndexOutput
		require.NoError(t, json.Unmarshal([]byte(stdout), &result))
		assert.Equal(t, index, result.Content)

		skillFiles, err := filepath.Glob(filepath.Join(skillsDir, "*", "SKILL.md"))
		require.NoError(t, err)
		require.Len(t, result.Skills, len(skillFiles))

		for _, name := range result.Skills {
			assert.Contains(t, index, "- "+name+": ")
		}
	})

	t.Run("prints a skill by its name", func(t *testing.T) {
		expected, err := os.ReadFile(filepath.Join(skillsDir, "identity-drift", "SKILL.md"))
		require.NoError(t, err)

		stdout, stderr, err := executeCommand(t, buildTestRootCommand(), "skills", "identity-drift")
		require.NoError(t, err, stderr)
		assert.Equal(t, string(expected), stdout)

		stdout, stderr, err = executeCommand(t, buildTestRootCommand(), "skills", "identity-drift", "--json")
		require.NoError(t, err, stderr)

		var result skillOutput
		require.NoError(t, json.Unmarshal([]byte(stdout), &result))
		assert.Equal(t, skillOutput{Name: "identity-drift", Content: string(expected)}, result)
	})

	t.Run("fails and lists the skills when the name is unknown", func(t *testing.T) {
		_, stderr, err := executeCommand(t, buildTestRootCommand(), "skills", "missing")

		require.Error(t, err)
		assert.Contains(t, stderr, `unknown skill "missing": pass one of: identity-drift`)
	})
}
