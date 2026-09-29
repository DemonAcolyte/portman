package cmd

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	portscanner "github.com/DemonAcolyte/portman/internal/port"
	"github.com/DemonAcolyte/portman/internal/process"
	"github.com/DemonAcolyte/portman/pkg/models"
)

type fakeManager struct {
	processes []models.Process
	process   models.Process
	findErr   error
	listErr   error
}

func (m fakeManager) List() ([]models.Process, error)       { return m.processes, m.listErr }
func (m fakeManager) FindByPID(int) (models.Process, error) { return m.process, m.findErr }
func (m fakeManager) Kill(int) error                        { return nil }

type fakeScanner struct {
	connections     []models.Connection
	portConnections []models.Connection
	listErr         error
	listCalls       int
	findCalls       int
	port            int
}

func (s *fakeScanner) List() ([]models.Connection, error) {
	s.listCalls++
	return s.connections, s.listErr
}

func (s *fakeScanner) FindByPort(port int) ([]models.Connection, error) {
	s.findCalls++
	s.port = port
	return s.portConnections, nil
}

var _ process.Manager = fakeManager{}
var _ portscanner.Scanner = (*fakeScanner)(nil)

func TestRunList(t *testing.T) {
	var output bytes.Buffer
	err := runList(&output,
		fakeManager{processes: []models.Process{{PID: 7, Name: "worker", User: "alice", Command: "worker --serve"}}},
		&fakeScanner{connections: []models.Connection{{Protocol: "tcp", State: "LISTEN", LocalAddr: "::1", LocalPort: 8080, RemoteAddr: "*", ProcessName: "worker"}}},
	)
	if err != nil {
		t.Fatalf("runList() error = %v", err)
	}

	want := "PROCESSES\nPID  NAME    USER   COMMAND\n7    worker  alice  worker --serve\n\nCONNECTIONS\nPROTOCOL  STATE   LOCAL  PORT  REMOTE  PID  PROCESS\ntcp       LISTEN  ::1    8080  *:*     0    worker\n"
	if output.String() != want {
		t.Errorf("runList() output =\n%s\nwant\n%s", output.String(), want)
	}
}

func TestRunListUsesFindByPortWhenPortProvided(t *testing.T) {
	var output bytes.Buffer
	scanner := &fakeScanner{portConnections: []models.Connection{{Protocol: "tcp", LocalAddr: "127.0.0.1", LocalPort: 8080}}}

	err := runList(&output, fakeManager{}, scanner, 8080)
	if err != nil {
		t.Fatalf("runList() error = %v", err)
	}
	if scanner.listCalls != 0 || scanner.findCalls != 1 || scanner.port != 8080 {
		t.Errorf("scanner calls = List:%d FindByPort:%d(%d), want List:0 FindByPort:1(8080)", scanner.listCalls, scanner.findCalls, scanner.port)
	}
}

func TestRunListCommandRoutesPortFlagToFindByPort(t *testing.T) {
	var output bytes.Buffer
	command := &cobra.Command{}
	command.SetOut(&output)
	command.Flags().Int("port", 0, "")
	command.Flags().Bool("json", false, "")
	command.Flags().Bool("all", false, "")
	if err := command.Flags().Set("port", "8080"); err != nil {
		t.Fatal(err)
	}
	scanner := &fakeScanner{}

	if err := runListCommand(command, fakeManager{}, scanner); err != nil {
		t.Fatalf("runListCommand() error = %v", err)
	}
	if scanner.listCalls != 0 || scanner.findCalls != 1 || scanner.port != 8080 {
		t.Errorf("scanner calls = List:%d FindByPort:%d(%d), want List:0 FindByPort:1(8080)", scanner.listCalls, scanner.findCalls, scanner.port)
	}
}

func TestRunListUsesListWithoutPort(t *testing.T) {
	var output bytes.Buffer
	scanner := &fakeScanner{}

	if err := runList(&output, fakeManager{}, scanner); err != nil {
		t.Fatalf("runList() error = %v", err)
	}
	if scanner.listCalls != 1 || scanner.findCalls != 0 {
		t.Errorf("scanner calls = List:%d FindByPort:%d, want List:1 FindByPort:0", scanner.listCalls, scanner.findCalls)
	}
}

func TestValidatePortRejectsInvalidValues(t *testing.T) {
	for _, port := range []int{0, -1, 65536} {
		if err := validatePort(port); err == nil {
			t.Errorf("validatePort(%d) error = nil, want error", port)
		}
	}
	if err := validatePort(1); err != nil {
		t.Errorf("validatePort(1) error = %v", err)
	}
	if err := validatePort(65535); err != nil {
		t.Errorf("validatePort(65535) error = %v", err)
	}
}

func TestRunListCommandRejectsInvalidPortFlag(t *testing.T) {
	for _, port := range []string{"0", "-1", "65536"} {
		t.Run(port, func(t *testing.T) {
			command := &cobra.Command{}
			command.Flags().Int("port", 0, "")
			command.Flags().Bool("json", false, "")
			command.Flags().Bool("all", false, "")
			if err := command.Flags().Set("port", port); err != nil {
				t.Fatal(err)
			}
			scanner := &fakeScanner{}

			if err := runListCommand(command, fakeManager{}, scanner); err == nil {
				t.Errorf("runListCommand(--port %s) error = nil, want error", port)
			}
			if scanner.listCalls != 0 || scanner.findCalls != 0 {
				t.Errorf("scanner calls = List:%d FindByPort:%d, want none", scanner.listCalls, scanner.findCalls)
			}
		})
	}
}

func TestRunListPrintsConnectionsHeaderForEmptyPortResult(t *testing.T) {
	var output bytes.Buffer
	scanner := &fakeScanner{}

	if err := runList(&output, fakeManager{}, scanner, 8080); err != nil {
		t.Fatalf("runList() error = %v", err)
	}
	if got, want := output.String(), "PROCESSES\nPID  NAME  USER  COMMAND\n\nCONNECTIONS\nPROTOCOL  STATE  LOCAL  PORT  REMOTE  PID  PROCESS\n"; got != want {
		t.Errorf("runList() output =\n%s\nwant\n%s", got, want)
	}
}

func TestRunListCommandJSON(t *testing.T) {
	for _, test := range []struct {
		name     string
		port     string
		wantPort int
	}{
		{name: "all"},
		{name: "filtered", port: "8080", wantPort: 8080},
	} {
		t.Run(test.name, func(t *testing.T) {
			var output bytes.Buffer
			command := &cobra.Command{}
			command.SetOut(&output)
			command.Flags().Int("port", 0, "")
			command.Flags().Bool("json", false, "")
			command.Flags().Bool("all", false, "")
			if err := command.Flags().Set("json", "true"); err != nil {
				t.Fatal(err)
			}
			if test.port != "" {
				if err := command.Flags().Set("port", test.port); err != nil {
					t.Fatal(err)
				}
			}
			scanner := &fakeScanner{
				connections:     []models.Connection{{LocalAddr: "127.0.0.2", LocalPort: 1234}, {LocalAddr: "0.0.0.0", LocalPort: 1234}},
				portConnections: []models.Connection{{LocalAddr: "::1", LocalPort: 8080}, {LocalAddr: "*", LocalPort: 8080}},
			}
			manager := fakeManager{listErr: errors.New("process listing should not run")}
			if err := runListCommand(command, manager, scanner); err != nil {
				t.Fatal(err)
			}
			var result listResult
			if err := json.Unmarshal(output.Bytes(), &result); err != nil {
				t.Fatalf("invalid JSON: %v", err)
			}
			if len(result.Processes) != 0 || len(result.Connections) != 1 {
				t.Errorf("JSON result = %#v", result)
			}
			if test.wantPort == 0 {
				if scanner.listCalls != 1 || scanner.findCalls != 0 || result.Connections[0].LocalPort != 1234 {
					t.Errorf("unfiltered JSON: scanner = %#v; result = %#v", scanner, result)
				}
			} else if scanner.listCalls != 0 || scanner.findCalls != 1 || scanner.port != test.wantPort || result.Connections[0].LocalPort != test.wantPort {
				t.Errorf("filtered JSON: scanner = %#v; result = %#v", scanner, result)
			}
		})
	}
}

func TestRunListCommandJSONEmptyArrays(t *testing.T) {
	var output bytes.Buffer
	command := &cobra.Command{}
	command.SetOut(&output)
	command.Flags().Bool("json", true, "")
	command.Flags().Bool("all", false, "")
	if err := runListCommand(command, fakeManager{}, &fakeScanner{}); err != nil {
		t.Fatal(err)
	}
	if got, want := output.String(), "{\"processes\":[],\"connections\":[]}\n"; got != want {
		t.Errorf("output = %q, want %q", got, want)
	}
}

func TestRunListCommandJSONScannerError(t *testing.T) {
	var output bytes.Buffer
	command := &cobra.Command{}
	command.SetOut(&output)
	command.Flags().Bool("json", true, "")
	command.Flags().Bool("all", false, "")
	if err := runListCommand(command, fakeManager{}, &fakeScanner{listErr: errors.New("ss unavailable")}); err == nil {
		t.Error("expected scanner error")
	}
	if output.Len() != 0 {
		t.Errorf("partial JSON output = %q", output.String())
	}
}

func TestRunListCommandDefaultsToLoopbackConnectionsOnly(t *testing.T) {
	var output bytes.Buffer
	command := &cobra.Command{}
	command.SetOut(&output)
	command.Flags().Int("port", 0, "")
	command.Flags().Bool("json", false, "")
	command.Flags().Bool("all", false, "")
	manager := fakeManager{listErr: errors.New("process listing should not run")}
	scanner := &fakeScanner{connections: []models.Connection{
		{Protocol: "tcp", State: "LISTEN", LocalAddr: "127.0.0.1", LocalPort: 8080},
		{Protocol: "tcp", State: "LISTEN", LocalAddr: "127.4.3.2", LocalPort: 8181},
		{Protocol: "tcp", State: "LISTEN", LocalAddr: "::1", LocalPort: 5432},
		{Protocol: "tcp", LocalAddr: "0.0.0.0", LocalPort: 80},
		{Protocol: "tcp", LocalAddr: "::", LocalPort: 443},
		{Protocol: "tcp", LocalAddr: "*", LocalPort: 9000},
	}}
	if err := runListCommand(command, manager, scanner); err != nil {
		t.Fatal(err)
	}
	got := output.String()
	if strings.Contains(got, "PROCESSES") || strings.Contains(got, "0.0.0.0") || strings.Contains(got, "*:443") || strings.Contains(got, "*:9000") {
		t.Errorf("default output includes processes or non-local sockets: %q", got)
	}
	for _, local := range []string{"127.0.0.1", "127.4.3.2", "::1", "8080", "8181", "5432"} {
		if !strings.Contains(got, local) {
			t.Errorf("default output missing %s: %q", local, got)
		}
	}
}

func TestRunListCommandAllRestoresProcessAndNonLocalConnections(t *testing.T) {
	var output bytes.Buffer
	command := &cobra.Command{}
	command.SetOut(&output)
	command.Flags().Int("port", 0, "")
	command.Flags().Bool("json", true, "")
	command.Flags().Bool("all", true, "")
	manager := fakeManager{processes: []models.Process{{PID: 42}}}
	scanner := &fakeScanner{connections: []models.Connection{{LocalAddr: "0.0.0.0", LocalPort: 8080}}}
	if err := runListCommand(command, manager, scanner); err != nil {
		t.Fatal(err)
	}
	var result listResult
	if err := json.Unmarshal(output.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Processes) != 1 || result.Processes[0].PID != 42 || len(result.Connections) != 1 || result.Connections[0].LocalAddr != "0.0.0.0" {
		t.Errorf("--all JSON result = %#v", result)
	}
}

func TestRunListCommandPortFiltersWithinLocalhostByDefault(t *testing.T) {
	var output bytes.Buffer
	command := &cobra.Command{}
	command.SetOut(&output)
	command.Flags().Int("port", 0, "")
	command.Flags().Bool("json", true, "")
	command.Flags().Bool("all", false, "")
	if err := command.Flags().Set("port", "8080"); err != nil {
		t.Fatal(err)
	}
	scanner := &fakeScanner{portConnections: []models.Connection{
		{LocalAddr: "::1", LocalPort: 8080},
		{LocalAddr: "0.0.0.0", LocalPort: 8080},
	}}
	if err := runListCommand(command, fakeManager{}, scanner); err != nil {
		t.Fatal(err)
	}
	var result listResult
	if err := json.Unmarshal(output.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if scanner.findCalls != 1 || scanner.listCalls != 0 || len(result.Connections) != 1 || result.Connections[0].LocalAddr != "::1" {
		t.Errorf("filtered local result = %#v; scanner = %#v", result, scanner)
	}
}
