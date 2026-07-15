package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
)

var listCmd = &cobra.Command{
	Use:   "list",
	Short: "List running processes and ports",
	RunE: func(cmd *cobra.Command, args []string) error {
		fmt.Fprintln(cmd.OutOrStdout(), "Process and port listing coming soon breh")
		return nil
	},
}

func init() {
	rootCmd.AddCommand(listCmd)
}
