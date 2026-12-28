package cli

import (
	"embed"
	"fmt"
	"io"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/spf13/cobra"
)

type docsIndexOutput struct {
	Path    string   `json:"path"`
	Content string   `json:"content"`
	Docs    []string `json:"docs"`
}

type docOutput struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

const (
	embeddedDocsRoot  = "embedded_docs"
	embeddedDocsDir   = "embedded_docs/docs"
	docsIndexPathName = "llms.txt"
	docsLong          = `Print the embedded open-iga documentation.
With no argument, prints llms.txt (the index of docs).
With a relative path from llms.txt (for example "docs/setup.md"), prints that document.
With --json, prints a JSON object with path and content (and docs with all embedded paths when no path is given).`
	docsExample = `  open-iga docs
  open-iga docs --json
  open-iga docs docs/setup.md
  open-iga docs docs/setup.md --json`
)

//go:embed embedded_docs/llms.txt
var embeddedDocsIndex string

//go:embed all:embedded_docs/docs
var embeddedDocsFS embed.FS

func buildDocsCommand() *cobra.Command {
	var asJSON bool

	docsCommand := &cobra.Command{
		Use:     "docs [path]",
		Short:   "Print the embedded open-iga documentation",
		Long:    docsLong,
		Example: docsExample,
		Args:    cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runDocsCommand(cmd.OutOrStdout(), args, asJSON)
		},
	}
	docsCommand.Flags().BoolVar(&asJSON, "json", false, "print JSON output instead of raw markdown")

	return docsCommand
}

func runDocsCommand(output io.Writer, args []string, asJSON bool) error {
	availableDocs, err := listEmbeddedDocs()
	if err != nil {
		return err
	}

	if len(args) == 0 {
		return writeDocsIndex(output, availableDocs, asJSON)
	}

	return writeEmbeddedDoc(output, availableDocs, args[0], asJSON)
}

func writeDocsIndex(output io.Writer, availableDocs []string, asJSON bool) error {
	if asJSON {
		return printAsJSON(output, docsIndexOutput{
			Path:    docsIndexPathName,
			Content: embeddedDocsIndex,
			Docs:    availableDocs,
		})
	}

	if _, err := io.WriteString(output, embeddedDocsIndex); err != nil {
		return fmt.Errorf("write docs index: %w", err)
	}

	return nil
}

func writeEmbeddedDoc(output io.Writer, availableDocs []string, docPath string, asJSON bool) error {
	if !slices.Contains(availableDocs, docPath) {
		return fmt.Errorf("unknown doc %q: run \"open-iga docs\" for the index, or pass one of: %s", docPath, strings.Join(availableDocs, ", "))
	}

	content, err := embeddedDocsFS.ReadFile(path.Join(embeddedDocsRoot, docPath))
	if err != nil {
		return fmt.Errorf("read embedded doc %q: %w", docPath, err)
	}

	if asJSON {
		return printAsJSON(output, docOutput{
			Path:    docPath,
			Content: string(content),
		})
	}

	if _, err := output.Write(content); err != nil {
		return fmt.Errorf("write embedded doc %q: %w", docPath, err)
	}

	return nil
}

func listEmbeddedDocs() ([]string, error) {
	entries, err := fs.ReadDir(embeddedDocsFS, embeddedDocsDir)
	if err != nil {
		return nil, fmt.Errorf("list embedded docs: %w", err)
	}

	docs := make([]string, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".md") {
			docs = append(docs, "docs/"+entry.Name())
		}
	}

	return docs, nil
}
