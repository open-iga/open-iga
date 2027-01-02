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
		for _, name := range []string{"build-connector", "identity-drift"} {
			expected, err := os.ReadFile(filepath.Join(skillsDir, name, "SKILL.md"))
			require.NoError(t, err)

			stdout, stderr, err := executeCommand(t, buildTestRootCommand(), "skills", name)
			require.NoError(t, err, stderr)
			assert.Equal(t, string(expected), stdout)

			stdout, stderr, err = executeCommand(t, buildTestRootCommand(), "skills", name, "--json")
			require.NoError(t, err, stderr)

			var result skillOutput
			require.NoError(t, json.Unmarshal([]byte(stdout), &result))
			assert.Equal(t, skillOutput{Name: name, Content: string(expected)}, result)
		}
	})

	t.Run("fails and lists the skills when the name is unknown", func(t *testing.T) {
		_, stderr, err := executeCommand(t, buildTestRootCommand(), "skills", "missing")

		require.Error(t, err)
		assert.Contains(t, stderr, `unknown skill "missing": pass one of: build-connector, identity-drift`)
	})
}
