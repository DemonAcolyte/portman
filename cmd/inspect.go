package cmd

import (
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"text/tabwriter"

	"github.com/spf13/cobra"

	portscanner "github.com/DemonAcolyte/portman/internal/port"
	"github.com/DemonAcolyte/portman/internal/process"
	"github.com/DemonAcolyte/portman/pkg/models"
)

var inspectCmd = &cobra.Command{
	Use:   "inspect <pid>",
	Short: "Show a process and its visible network connections",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return runInspectCommand(cmd, args[0], process.NewManager(), portscanner.NewScanner())
	},
}

func init() {
	inspectCmd.Flags().Bool("json", false, "output results as JSON")
	rootCmd.AddCommand(inspectCmd)
}

type inspectResult struct {
	Process     models.Process      `json:"process"`
	Connections []models.Connection `json:"connections"`
}

func runInspectCommand(cmd *cobra.Command, pidText string, manager process.Manager, scanner portscanner.Scanner) error {
	pid, err := strconv.Atoi(pidText)
	if err != nil || pid <= 0 {
		return fmt.Errorf("invalid PID: %s", pidText)
	}
	jsonOutput, err := cmd.Flags().GetBool("json")
	if err != nil {
		return err
	}

	result, err := collectInspect(pid, manager, scanner)
	if err != nil {
		return err
	}
	if jsonOutput {
		return json.NewEncoder(cmd.OutOrStdout()).Encode(result)
	}
	return writeInspect(cmd.OutOrStdout(), result)
}

func collectInspect(pid int, manager process.Manager, scanner portscanner.Scanner) (inspectResult, error) {
	item, err := manager.FindByPID(pid)
	if err != nil {
		return inspectResult{}, fmt.Errorf("find process %d: %w", pid, err)
	}
	connections, err := scanner.List()
	if err != nil {
		return inspectResult{}, fmt.Errorf("list ports: %w", err)
	}
	owned := make([]models.Connection, 0)
	for _, connection := range connections {
		if connection.PID == pid {
			owned = append(owned, connection)
		}
	}
	return inspectResult{Process: item, Connections: owned}, nil
}

func writeInspect(output io.Writer, result inspectResult) error {
	writer := tabwriter.NewWriter(output, 0, 4, 2, ' ', 0)
	fmt.Fprintln(writer, "PROCESS")
	fmt.Fprintln(writer, "PID\tNAME\tUSER\tCOMMAND")
	fmt.Fprintf(writer, "%d\t%s\t%s\t%s\n\n", result.Process.PID, result.Process.Name, result.Process.User, result.Process.Command)
	writeConnections(writer, result.Connections)
	return writer.Flush()
}
