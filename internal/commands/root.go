package commands

import (
	"os"

	"github.com/semyonkotliarenko/hibob-cli/internal/config"
	"github.com/semyonkotliarenko/hibob-cli/internal/output"
	"github.com/spf13/cobra"
)

var outputFormat string

var rootCmd = &cobra.Command{
	Use:   "hibob",
	Short: "HiBob CLI - interact with HiBob API",
	Long:  "Command-line tool for the HiBob HR platform API.",
	PersistentPreRun: func(cmd *cobra.Command, args []string) {
		config.Init()
	},
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

func init() {
	rootCmd.PersistentFlags().StringVarP(
		&outputFormat, "output", "o", "pretty",
		"Output format: pretty, json",
	)
}

func printResult(data []byte) {
	output.Print(data, outputFormat)
}
