package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDocsCommand(t *testing.T) {
	t.Run("prints llms.txt when no path is given", func(t *testing.T) {
		expected, err := os.ReadFile(filepath.Join("..", "..", "..", "llms.txt"))
		require.NoError(t, err)

		stdout, stderr, err := executeCommand(t, buildTestRootCommand(), "docs")

		require.NoError(t, err)
		assert.Empty(t, stderr)
		assert.Equal(t, string(expected), stdout)
	})

	t.Run("prints llms.txt and embedded paths as JSON with --json", func(t *testing.T) {
		expectedIndex, err := os.ReadFile(filepath.Join("..", "..", "..", "llms.txt"))
		require.NoError(t, err)

		stdout, stderr, err := executeCommand(t, buildTestRootCommand(), "docs", "--json")

		require.NoError(t, err)
		assert.Empty(t, stderr)

		var result docsIndexOutput
		require.NoError(t, json.Unmarshal([]byte(stdout), &result))
		assert.Equal(t, "llms.txt", result.Path)
		assert.Equal(t, string(expectedIndex), result.Content)
		assert.Subset(t, result.Docs, readRepoDocPaths(t))
	})

	t.Run("prints every file that llms.txt links to", func(t *testing.T) {
		index, _, err := executeCommand(t, buildTestRootCommand(), "docs")
		require.NoError(t, err)

		links := regexp.MustCompile(`\]\(([^):]+)\)`).FindAllStringSubmatch(index, -1)
		require.NotEmpty(t, links)
		for _, link := range links {
			_, stderr, err := executeCommand(t, buildTestRootCommand(), "docs", link[1])

			require.NoError(t, err, stderr)
		}
	})

	t.Run("prints the files that the API contract refers to", func(t *testing.T) {
		contract, _, err := executeCommand(t, buildTestRootCommand(), "docs", "openapi-spec/openapi.yml")
		require.NoError(t, err)

		references := regexp.MustCompile(`\$ref: '\./([^']+)'`).FindAllStringSubmatch(contract, -1)
		require.NotEmpty(t, references)
		for _, reference := range references {
			_, stderr, err := executeCommand(t, buildTestRootCommand(), "docs", "openapi-spec/"+reference[1])

			require.NoError(t, err, stderr)
		}
	})

	t.Run("prints every doc in docs/ by its relative path", func(t *testing.T) {
		docsDir := filepath.Join("..", "..", "..", "docs")
		for _, docPath := range readRepoDocPaths(t) {
			expected, err := os.ReadFile(filepath.Join(docsDir, strings.TrimPrefix(docPath, "docs/")))
			require.NoError(t, err)

			stdout, stderr, err := executeCommand(t, buildTestRootCommand(), "docs", docPath)

			require.NoError(t, err)
			assert.Empty(t, stderr)
			assert.Equal(t, string(expected), stdout)
		}
	})

	t.Run("prints a single doc as JSON with --json", func(t *testing.T) {
		expected, err := os.ReadFile(filepath.Join("..", "..", "..", "docs", "setup.md"))
		require.NoError(t, err)

		stdout, stderr, err := executeCommand(t, buildTestRootCommand(), "docs", "docs/setup.md", "--json")

		require.NoError(t, err)
		assert.Empty(t, stderr)

		var result docOutput
		require.NoError(t, json.Unmarshal([]byte(stdout), &result))
		assert.Equal(t, docOutput{
			Path:    "docs/setup.md",
			Content: string(expected),
		}, result)
	})

	t.Run("fails and lists valid paths when the doc path is unknown or not exact", func(t *testing.T) {
		for _, invalid := range []string{"docs/missing.md", "setup", "setup.md", "../llms.txt"} {
			_, stderr, err := executeCommand(t, buildTestRootCommand(), "docs", invalid)

			require.Error(t, err)
			assert.Contains(t, stderr, `unknown doc "`+invalid+`"`)
			assert.Contains(t, stderr, "docs/setup.md")
			assert.Contains(t, stderr, "docs/connector_cli.md")
			assert.Contains(t, stderr, `"open-iga docs --json"`)
			assert.NotContains(t, stderr, "openapi-spec/")
		}
	})

	t.Run("fails when more than one path is given", func(t *testing.T) {
		_, _, err := executeCommand(t, buildTestRootCommand(), "docs", "docs/setup.md", "docs/auth.md")

		require.Error(t, err)
	})
}

func readRepoDocPaths(t *testing.T) []string {
	t.Helper()

	entries, err := os.ReadDir(filepath.Join("..", "..", "..", "docs"))
	require.NoError(t, err)

	var paths []string
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".md") {
			paths = append(paths, "docs/"+entry.Name())
		}
	}
	require.NotEmpty(t, paths)

	return paths
}
