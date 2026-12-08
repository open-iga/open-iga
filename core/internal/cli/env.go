package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/open-iga/core/internal/common"
	"github.com/spf13/cobra"
)

func buildEnvCommand() *cobra.Command {
	var asJSON bool

	envCommand := &cobra.Command{
		Use:   "env",
		Short: "Print the env vars that core reads",
		Long: "Print the env vars that core reads, as a table.\n" +
			"With --json, print a JSON array instead. Each item has name, description, required (bool) and default (absent when there is none or it is empty).",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if asJSON {
				return printEnvVarsAsJSON(cmd.OutOrStdout(), common.ListEnvVars())
			}

			return printEnvVarsAsTable(cmd.OutOrStdout(), common.ListEnvVars())
		},
	}
	envCommand.Flags().BoolVar(&asJSON, "json", false, "print a JSON array instead of a table")

	return envCommand
}

func printEnvVarsAsJSON(output io.Writer, envVars []common.EnvVar) error {
	encoder := json.NewEncoder(output)
	encoder.SetIndent("", "  ")

	if err := encoder.Encode(envVars); err != nil {
		return fmt.Errorf("encode env vars: %w", err)
	}

	return nil
}

func printEnvVarsAsTable(output io.Writer, envVars []common.EnvVar) error {
	var rows strings.Builder
	rows.WriteString("NAME\tREQUIRED\tDEFAULT\tDESCRIPTION\n")
	for _, envVar := range envVars {
		fmt.Fprintf(&rows, "%s\t%s\t%s\t%s\n", envVar.Name, strconv.FormatBool(envVar.Required), toTableDefault(envVar.Default), envVar.Description)
	}

	table := tabwriter.NewWriter(output, 0, 0, 2, ' ', 0)
	if _, err := io.WriteString(table, rows.String()); err != nil {
		return fmt.Errorf("write env vars table: %w", err)
	}

	if err := table.Flush(); err != nil {
		return fmt.Errorf("write env vars table: %w", err)
	}

	return nil
}

func toTableDefault(defaultValue string) string {
	if defaultValue == "" {
		return "-"
	}

	return defaultValue
}
