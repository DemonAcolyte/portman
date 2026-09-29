package cmd

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	portscanner "github.com/DemonAcolyte/portman/internal/port"
	"github.com/DemonAcolyte/portman/internal/process"
)

var killCmd = &cobra.Command{
	Use:   "kill",
	Short: "Interactively terminate a process using a localhost port",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return runKillCommand(cmd, process.NewManager(), portscanner.NewScanner(), term.IsTerminal)
	},
}

func init() {
	killCmd.Flags().Bool("all", false, "show every process instead of localhost port owners")
	rootCmd.AddCommand(killCmd)
}

func runKillCommand(cmd *cobra.Command, manager process.Terminator, scanner portscanner.Scanner, isTerminal func(int) bool) error {
	input, inputIsFile := cmd.InOrStdin().(*os.File)
	output, outputIsFile := cmd.OutOrStdout().(*os.File)
	if !inputIsFile || !outputIsFile || !isTerminal(int(input.Fd())) || !isTerminal(int(output.Fd())) {
		return fmt.Errorf("kill requires an interactive terminal for input and output")
	}
	showAll, err := cmd.Flags().GetBool("all")
	if err != nil {
		return err
	}
	return runKill(input, output, manager, scanner, showAll)
}

func runKill(input io.Reader, output io.Writer, manager process.Terminator, scanner portscanner.Scanner, showAll bool) error {
	var portsByPID map[int][]int
	if !showAll {
		var err error
		portsByPID, err = loopbackPortsByPID(scanner)
		if err != nil {
			return fmt.Errorf("list localhost ports: %w", err)
		}
		if len(portsByPID) == 0 {
			_, err := fmt.Fprintln(output, "No localhost processes with visible PIDs. Use --all to show every process.")
			return err
		}
	}

	candidates, err := manager.ListCandidates()
	if err != nil {
		return fmt.Errorf("list processes: %w", err)
	}
	defer func() {
		for _, candidate := range candidates {
			candidate.Close()
		}
	}()
	selectable := make([]process.Candidate, 0, len(candidates))
	for _, candidate := range candidates {
		if candidate.Process.PID > 1 && candidate.Process.PID != os.Getpid() && (showAll || len(portsByPID[candidate.Process.PID]) > 0) {
			selectable = append(selectable, candidate)
		}
	}
	if len(selectable) == 0 {
		message := "No localhost processes with visible PIDs. Use --all to show every process."
		if showAll {
			message = "No processes available for termination."
		}
		_, err := fmt.Fprintln(output, message)
		return err
	}

	reader := bufio.NewReader(input)
	title := "Localhost processes"
	if showAll {
		title = "All processes (ports not scanned)"
	}
	if _, err := fmt.Fprintf(output, "\n%s (%d)\n", title, len(selectable)); err != nil {
		return err
	}
	commandWidth := 38
	if terminal, ok := output.(*os.File); ok {
		if width, _, err := term.GetSize(int(terminal.Fd())); err == nil {
			commandWidth = max(16, min(64, width-62))
		}
	}
	writer := tabwriter.NewWriter(output, 0, 4, 2, ' ', 0)
	if _, err := fmt.Fprintln(writer, "#\tPORT(S)\tPID\tPROCESS\tCOMMAND"); err != nil {
		return err
	}
	for index, candidate := range selectable {
		ports := "-"
		if !showAll {
			ports = formatPortPreview(portsByPID[candidate.Process.PID], 2)
		}
		if _, err := fmt.Fprintf(writer, "%d\t%s\t%d\t%s\t%s\n", index+1, ports, candidate.Process.PID, shortQuoted(candidate.Process.Name, 20), shortQuoted(candidate.Process.Command, commandWidth)); err != nil {
			return err
		}
	}
	if err := writer.Flush(); err != nil {
		return err
	}
	if _, err := fmt.Fprint(output, "\nChoose # (q to cancel): "); err != nil {
		return err
	}
	choice, err := readKillLine(reader)
	if err != nil {
		if err == io.EOF {
			return writeCancellation(output)
		}
		return err
	}
	choice = strings.TrimSpace(choice)
	if choice == "" || strings.EqualFold(choice, "q") {
		return writeCancellation(output)
	}
	index, err := strconv.Atoi(choice)
	if err != nil || index < 1 || index > len(selectable) {
		return fmt.Errorf("invalid process selection %q", choice)
	}
	selected := selectable[index-1]
	if _, err := fmt.Fprintf(output, "\nSelected: PID %d  %s", selected.Process.PID, strconv.QuoteToASCII(selected.Process.Name)); err != nil {
		return err
	}
	if !showAll {
		if _, err := fmt.Fprintf(output, "  PORT(S): %s", formatPortPreview(portsByPID[selected.Process.PID], 4)); err != nil {
			return err
		}
	}
	if _, err := fmt.Fprint(output, "\nSend SIGTERM? [y/N]: "); err != nil {
		return err
	}
	answer, err := readKillLine(reader)
	if err != nil {
		if err == io.EOF {
			return writeCancellation(output)
		}
		return err
	}
	if strings.TrimSpace(answer) != "y" {
		return writeCancellation(output)
	}
	if !showAll {
		currentPorts, err := loopbackPortsByPID(scanner)
		if err != nil {
			return fmt.Errorf("recheck localhost ports: %w", err)
		}
		if !sharesPort(portsByPID[selected.Process.PID], currentPorts[selected.Process.PID]) {
			return fmt.Errorf("PID %d no longer owns a selected localhost port; no signal sent", selected.Process.PID)
		}
	}
	if err := manager.Terminate(selected); err != nil {
		return fmt.Errorf("terminate PID %d: %w", selected.Process.PID, err)
	}
	_, err = fmt.Fprintf(output, "SIGTERM sent to PID %d.\n", selected.Process.PID)
	return err
}

func loopbackPortsByPID(scanner portscanner.Scanner) (map[int][]int, error) {
	connections, err := scanner.List()
	if err != nil {
		return nil, err
	}
	ports := make(map[int][]int)
	seen := make(map[int]map[int]bool)
	for _, connection := range connections {
		if connection.PID <= 1 || connection.LocalPort <= 0 || !isLoopbackAddress(connection.LocalAddr) {
			continue
		}
		if seen[connection.PID] == nil {
			seen[connection.PID] = make(map[int]bool)
		}
		if !seen[connection.PID][connection.LocalPort] {
			ports[connection.PID] = append(ports[connection.PID], connection.LocalPort)
			seen[connection.PID][connection.LocalPort] = true
		}
	}
	for pid := range ports {
		sort.Ints(ports[pid])
	}
	return ports, nil
}

func formatPorts(ports []int) string {
	stringsByPort := make([]string, len(ports))
	for index, port := range ports {
		stringsByPort[index] = strconv.Itoa(port)
	}
	return strings.Join(stringsByPort, ",")
}

func formatPortPreview(ports []int, maxPorts int) string {
	if len(ports) > maxPorts {
		return fmt.Sprintf("%s (+%d more)", formatPorts(ports[:maxPorts]), len(ports)-maxPorts)
	}
	return formatPorts(ports)
}

func shortQuoted(value string, limit int) string {
	quoted := strconv.QuoteToASCII(value)
	if len(quoted) <= limit {
		return quoted
	}
	return quoted[:limit-4] + "...\""
}

func sharesPort(before, after []int) bool {
	for _, original := range before {
		for _, current := range after {
			if original == current {
				return true
			}
		}
	}
	return false
}

func readKillLine(reader *bufio.Reader) (string, error) {
	line, err := reader.ReadString('\n')
	if err != nil {
		return "", err
	}
	return line, nil
}

func writeCancellation(output io.Writer) error {
	_, err := fmt.Fprintln(output, "Cancelled; no signal sent.")
	return err
}
