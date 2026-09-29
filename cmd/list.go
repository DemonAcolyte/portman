package cmd

import (
	"encoding/json"
	"fmt"
	"io"
	"net/netip"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	portscanner "github.com/DemonAcolyte/portman/internal/port"
	"github.com/DemonAcolyte/portman/internal/process"
	"github.com/DemonAcolyte/portman/pkg/models"
)

var listCmd = &cobra.Command{
	Use:   "list",
	Short: "List localhost ports (use --all for all processes and ports)",
	RunE: func(cmd *cobra.Command, args []string) error {
		return runListCommand(cmd, process.NewManager(), portscanner.NewScanner())
	},
}

func init() {
	listCmd.Flags().Int("port", 0, "show connections bound to this local port")
	listCmd.Flags().Bool("all", false, "show all processes and ports, including non-localhost sockets")
	listCmd.Flags().Bool("json", false, "output results as JSON")
	rootCmd.AddCommand(listCmd)
}

func runListCommand(cmd *cobra.Command, manager process.Manager, scanner portscanner.Scanner) error {
	jsonOutput, err := cmd.Flags().GetBool("json")
	if err != nil {
		return err
	}
	showAll, err := cmd.Flags().GetBool("all")
	if err != nil {
		return err
	}

	var ports []int
	if cmd.Flags().Changed("port") {
		portNumber, err := cmd.Flags().GetInt("port")
		if err != nil {
			return err
		}
		if err := validatePort(portNumber); err != nil {
			return err
		}
		ports = append(ports, portNumber)
	}

	var result listResult
	if showAll {
		result, err = collectList(manager, scanner, ports...)
	} else {
		result, err = collectLocalList(scanner, ports...)
	}
	if err != nil {
		return err
	}
	if jsonOutput {
		return json.NewEncoder(cmd.OutOrStdout()).Encode(result)
	}
	return writeList(cmd.OutOrStdout(), result, showAll)
}

type listResult struct {
	Processes   []models.Process    `json:"processes"`
	Connections []models.Connection `json:"connections"`
}

func collectList(manager process.Manager, scanner portscanner.Scanner, ports ...int) (listResult, error) {
	processes, err := manager.List()
	if err != nil {
		return listResult{}, fmt.Errorf("list processes: %w", err)
	}

	connections, err := listConnections(scanner, ports...)
	if err != nil {
		return listResult{}, fmt.Errorf("list ports: %w", err)
	}
	if processes == nil {
		processes = []models.Process{}
	}
	if connections == nil {
		connections = []models.Connection{}
	}
	return listResult{Processes: processes, Connections: connections}, nil
}

func collectLocalList(scanner portscanner.Scanner, ports ...int) (listResult, error) {
	connections, err := listConnections(scanner, ports...)
	if err != nil {
		return listResult{}, fmt.Errorf("list ports: %w", err)
	}

	local := make([]models.Connection, 0)
	for _, connection := range connections {
		if isLoopbackAddress(connection.LocalAddr) {
			local = append(local, connection)
		}
	}
	return listResult{Processes: []models.Process{}, Connections: local}, nil
}

func isLoopbackAddress(localAddress string) bool {
	address, err := netip.ParseAddr(localAddress)
	return err == nil && address.Unmap().IsLoopback()
}

func listConnections(scanner portscanner.Scanner, ports ...int) ([]models.Connection, error) {
	if len(ports) > 0 {
		return scanner.FindByPort(ports[0])
	}
	return scanner.List()
}

func runList(output io.Writer, manager process.Manager, scanner portscanner.Scanner, ports ...int) error {
	result, err := collectList(manager, scanner, ports...)
	if err != nil {
		return err
	}
	return writeList(output, result, true)
}

func writeList(output io.Writer, result listResult, showProcesses bool) error {
	writer := tabwriter.NewWriter(output, 0, 4, 2, ' ', 0)
	if showProcesses {
		fmt.Fprintln(writer, "PROCESSES")
		fmt.Fprintln(writer, "PID\tNAME\tUSER\tCOMMAND")
		for _, item := range result.Processes {
			fmt.Fprintf(writer, "%d\t%s\t%s\t%s\n", item.PID, item.Name, item.User, item.Command)
		}
		fmt.Fprintln(writer)
	}
	writeConnections(writer, result.Connections)
	return writer.Flush()
}

func writeConnections(writer io.Writer, connections []models.Connection) {
	fmt.Fprintln(writer, "CONNECTIONS")
	fmt.Fprintln(writer, "PROTOCOL\tSTATE\tLOCAL\tPORT\tREMOTE\tPID\tPROCESS")
	for _, item := range connections {
		port := fmt.Sprint(item.LocalPort)
		if item.LocalPort == 0 {
			port = "*"
		}
		fmt.Fprintf(writer, "%s\t%s\t%s\t%s\t%s\t%d\t%s\n", item.Protocol, item.State, item.LocalAddr, port, formatEndpoint(item.RemoteAddr, item.RemotePort), item.PID, item.ProcessName)
	}
}

func validatePort(portNumber int) error {
	if portNumber < 1 || portNumber > 65535 {
		return fmt.Errorf("invalid port: %d", portNumber)
	}
	return nil
}

func formatEndpoint(address string, port int) string {
	if strings.Contains(address, ":") {
		address = "[" + address + "]"
	}
	if port == 0 {
		return address + ":*"
	}
	return fmt.Sprintf("%s:%d", address, port)
}
