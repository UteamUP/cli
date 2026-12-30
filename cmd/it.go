package cmd

import (
	"github.com/spf13/cobra"
)

var itCmd = &cobra.Command{
	Use:   "it",
	Short: "Manage IT Management agents and approved host commands",
	Long:  `Manage IT Management agents and P90 host command allowlists.`,
}

func init() {
	rootCmd.AddCommand(itCmd)
	itCmd.AddCommand(itCommandCmd)
	itCmd.AddCommand(itAgentCmd)
}
