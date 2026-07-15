package cmd

import "github.com/spf13/cobra"

var rootCmd = &cobra.Command{
	Use:   "portman",
	Short: "Inspect process and network ports",
}

func Execute() error {
	return rootCmd.Execute()
}
