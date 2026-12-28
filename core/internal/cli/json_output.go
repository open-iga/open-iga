package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

type errorOutput struct {
	Error string `json:"error"`
}

// helpOutput is the help of one command, for --help --json.
type helpOutput struct {
	Command     string              `json:"command"`
	Description string              `json:"description"`
	Usage       string              `json:"usage"`
	Example     string              `json:"example,omitempty"`
	Commands    []helpCommandOutput `json:"commands"`
	Flags       []helpFlagOutput    `json:"flags"`
}

type helpCommandOutput struct {
	Command     string `json:"command"`
	Description string `json:"description"`
}

type helpFlagOutput struct {
	Name        string `json:"name"`
	Shorthand   string `json:"shorthand,omitempty"`
	Type        string `json:"type"`
	Description string `json:"description"`
	Default     string `json:"default,omitempty"`
	Required    bool   `json:"required"`
}

const jsonFlag = "json"

func isJSONRequested(cmd *cobra.Command) bool {
	flag := cmd.Flag(jsonFlag)

	return flag != nil && flag.Value.String() == "true"
}

// hasJSONArg reads the raw args, because cobra does not parse --json when it fails on an earlier arg.
// The last --json wins, and the args after "--" are not flags.
func hasJSONArg(rootCommand *cobra.Command, args []string) bool {
	// Find returns the closest command also when it fails
	command, _, _ := rootCommand.Find(args)
	asJSON := false

	for index := 0; index < len(args) && args[index] != "--"; index++ {
		name, value, hasValue := strings.Cut(args[index], "=")

		switch {
		case name == "--"+jsonFlag && hasValue:
			asJSON, _ = strconv.ParseBool(value)
		case name == "--"+jsonFlag:
			asJSON = true
		case !hasValue && takesNextArg(command, name):
			index++
		}
	}

	return asJSON
}

// takesNextArg reports whether arg is a flag that reads its value from the next arg, for example --env-file.
func takesNextArg(cmd *cobra.Command, arg string) bool {
	name, isLongFlag := strings.CutPrefix(arg, "--")
	if !isLongFlag {
		return false
	}

	flag := cmd.Flag(name)

	return flag != nil && flag.NoOptDefVal == ""
}

func printAsJSON(output io.Writer, value any) error {
	encoder := json.NewEncoder(output)
	encoder.SetIndent("", "  ")
	encoder.SetEscapeHTML(false)

	if err := encoder.Encode(value); err != nil {
		return fmt.Errorf("encode the result: %w", err)
	}

	return nil
}

// printErrorAsJSON prints the error on one line, the same as the JSON logs on stderr.
func printErrorAsJSON(stderr io.Writer, commandErr error) {
	encoder := json.NewEncoder(stderr)
	encoder.SetEscapeHTML(false)
	_ = encoder.Encode(errorOutput{Error: commandErr.Error()})
}

func toHelpOutput(cmd *cobra.Command) helpOutput {
	help := helpOutput{
		Command:     cmd.CommandPath(),
		Description: cmd.Long,
		Usage:       cmd.UseLine(),
		Example:     cmd.Example,
		Commands:    []helpCommandOutput{},
		Flags:       []helpFlagOutput{},
	}
	if help.Description == "" {
		help.Description = cmd.Short
	}

	for _, subcommand := range cmd.Commands() {
		if subcommand.IsAvailableCommand() {
			help.Commands = append(help.Commands, helpCommandOutput{Command: subcommand.CommandPath(), Description: subcommand.Short})
		}
	}

	addFlag := func(flag *pflag.Flag) {
		help.Flags = append(help.Flags, toHelpFlagOutput(flag))
	}
	cmd.LocalFlags().VisitAll(addFlag)
	cmd.InheritedFlags().VisitAll(addFlag)

	return help
}

func toHelpFlagOutput(flag *pflag.Flag) helpFlagOutput {
	_, required := flag.Annotations[cobra.BashCompOneRequiredFlag]

	shorthand := ""
	if flag.Shorthand != "" {
		shorthand = "-" + flag.Shorthand
	}

	return helpFlagOutput{
		Name:        "--" + flag.Name,
		Shorthand:   shorthand,
		Type:        flag.Value.Type(),
		Description: flag.Usage,
		Default:     flag.DefValue,
		Required:    required,
	}
}
