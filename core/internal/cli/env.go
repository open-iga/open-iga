package cli

import (
	"fmt"
	"io"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/open-iga/core/internal/common"
	"github.com/spf13/cobra"
)

func buildEnvCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "env",
		Short: "Print the env vars that core reads",
		Long: "Print the env vars that core reads, as a table.\n" +
			"With --json, print a JSON array instead. Each item has name, description, required (bool), modes (array of strings: \"normal\", \"lean\") and default (absent when there is none or it is empty).",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if isJSONRequested(cmd) {
				return printAsJSON(cmd.OutOrStdout(), common.ListEnvVars())
			}

			return printEnvVarsAsTable(cmd.OutOrStdout(), common.ListEnvVars())
		},
	}
}

func printEnvVarsAsTable(output io.Writer, envVars []common.EnvVar) error {
	var rows strings.Builder
	rows.WriteString("NAME\tMODES\tREQUIRED\tDEFAULT\tDESCRIPTION\n")
	for _, envVar := range envVars {
		fmt.Fprintf(&rows, "%s\t%s\t%s\t%s\t%s\n", envVar.Name, strings.Join(envVar.Modes, ","), strconv.FormatBool(envVar.Required), toTableDefault(envVar.Default), envVar.Description)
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
