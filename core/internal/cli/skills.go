package cli

import (
	"embed"
	"fmt"
	"io"
	"path"
	"slices"
	"strings"

	"github.com/spf13/cobra"
)

type skillsIndexOutput struct {
	Content string   `json:"content"`
	Skills  []string `json:"skills"`
}

type skillOutput struct {
	Name    string `json:"name"`
	Content string `json:"content"`
}

const (
	embeddedSkillsRoot = "embedded_skills"
	skillsIndexName    = "skills.txt"
	skillFileName      = "SKILL.md"
	skillsLong         = `Print the embedded open-iga skills. A skill is a step-by-step guide that an LLM follows to do a task with this CLI.
With no argument, prints the list of skills.
With the name of a skill, prints that skill.
With --json, prints a JSON object with content, and skills (all names) or name (one skill).`
	skillsExample = `  open-iga skills
  open-iga skills --json
  open-iga skills identity-drift`
)

//go:embed embedded_skills
var embeddedSkillsFS embed.FS

func buildSkillsCommand() *cobra.Command {
	return &cobra.Command{
		Use:     "skills [name]",
		Short:   "Print the step-by-step guides for LLMs",
		Long:    skillsLong,
		Example: skillsExample,
		Args:    cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return printSkillsIndex(cmd.OutOrStdout(), isJSONRequested(cmd))
			}

			return printSkill(cmd.OutOrStdout(), args[0], isJSONRequested(cmd))
		},
	}
}

func printSkillsIndex(output io.Writer, asJSON bool) error {
	content, err := embeddedSkillsFS.ReadFile(path.Join(embeddedSkillsRoot, skillsIndexName))
	if err != nil {
		return fmt.Errorf("read skills index: %w", err)
	}

	if asJSON {
		names, err := listSkillNames()
		if err != nil {
			return err
		}

		return printAsJSON(output, skillsIndexOutput{Content: string(content), Skills: names})
	}

	return writeSkillContent(output, content)
}

func printSkill(output io.Writer, name string, asJSON bool) error {
	names, err := listSkillNames()
	if err != nil {
		return err
	}

	if !slices.Contains(names, name) {
		return fmt.Errorf("unknown skill %q: pass one of: %s", name, strings.Join(names, ", "))
	}

	content, err := embeddedSkillsFS.ReadFile(path.Join(embeddedSkillsRoot, name, skillFileName))
	if err != nil {
		return fmt.Errorf("read skill %q: %w", name, err)
	}

	if asJSON {
		return printAsJSON(output, skillOutput{Name: name, Content: string(content)})
	}

	return writeSkillContent(output, content)
}

func writeSkillContent(output io.Writer, content []byte) error {
	if _, err := output.Write(content); err != nil {
		return fmt.Errorf("write skill content: %w", err)
	}

	return nil
}

func listSkillNames() ([]string, error) {
	entries, err := embeddedSkillsFS.ReadDir(embeddedSkillsRoot)
	if err != nil {
		return nil, fmt.Errorf("list embedded skills: %w", err)
	}

	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			names = append(names, entry.Name())
		}
	}

	return names, nil
}
