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
	docsIndexPathName = "llms.txt"
	docsLong          = `Print the embedded open-iga documentation.
With no argument, prints llms.txt (the index of docs).
With a relative path from llms.txt (for example "docs/setup.md"), prints that document.
The API contract starts at openapi-spec/openapi.yml. Resolve its $ref paths against the path of the file that has them.
With --json, prints a JSON object with path and content (and docs with all embedded paths when no path is given).`
	docsExample = `  open-iga docs
  open-iga docs --json
  open-iga docs docs/setup.md
  open-iga docs docs/setup.md --json
  open-iga docs openapi-spec/openapi.yml`
)

// all: also embeds the files that start with "_", for example docs/_template.md
//
//go:embed embedded_docs/llms.txt embedded_docs/HYPOTHESIS.md all:embedded_docs/openapi-spec all:embedded_docs/docs
var embeddedDocsFS embed.FS

func buildDocsCommand() *cobra.Command {
	return &cobra.Command{
		Use:     "docs [path]",
		Short:   "Print the embedded open-iga documentation",
		Long:    docsLong,
		Example: docsExample,
		Args:    cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runDocsCommand(cmd.OutOrStdout(), args, isJSONRequested(cmd))
		},
	}
}

func runDocsCommand(output io.Writer, args []string, asJSON bool) error {
	availableDocs, err := listEmbeddedDocs()
	if err != nil {
		return err
	}

	if len(args) == 0 && asJSON {
		return writeDocsIndexAsJSON(output, availableDocs)
	}

	if len(args) == 0 {
		return writeEmbeddedDoc(output, availableDocs, docsIndexPathName, false)
	}

	return writeEmbeddedDoc(output, availableDocs, args[0], asJSON)
}

func writeDocsIndexAsJSON(output io.Writer, availableDocs []string) error {
	content, err := embeddedDocsFS.ReadFile(path.Join(embeddedDocsRoot, docsIndexPathName))
	if err != nil {
		return fmt.Errorf("read docs index: %w", err)
	}

	return printAsJSON(output, docsIndexOutput{Path: docsIndexPathName, Content: string(content), Docs: availableDocs})
}

func writeEmbeddedDoc(output io.Writer, availableDocs []string, docPath string, asJSON bool) error {
	if !slices.Contains(availableDocs, docPath) {
		return buildUnknownDocError(availableDocs, docPath)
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

// buildUnknownDocError leaves out the many openapi-spec files to keep the error short.
func buildUnknownDocError(availableDocs []string, docPath string) error {
	var listedDocs []string
	for _, availableDoc := range availableDocs {
		if !strings.HasPrefix(availableDoc, "openapi-spec/") {
			listedDocs = append(listedDocs, availableDoc)
		}
	}

	return fmt.Errorf("unknown doc %q: run \"open-iga docs --json\" for all paths, or pass one of: %s", docPath, strings.Join(listedDocs, ", "))
}

func listEmbeddedDocs() ([]string, error) {
	var docs []string
	err := fs.WalkDir(embeddedDocsFS, embeddedDocsRoot, func(filePath string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if !entry.IsDir() && !strings.HasPrefix(entry.Name(), ".") {
			docs = append(docs, strings.TrimPrefix(filePath, embeddedDocsRoot+"/"))
		}

		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("list embedded docs: %w", err)
	}

	return docs, nil
}
