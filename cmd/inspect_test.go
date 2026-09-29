package cmd

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/DemonAcolyte/portman/pkg/models"
)

func inspectTestCommand(output *bytes.Buffer, jsonOutput bool) *cobra.Command {
	command := &cobra.Command{}
	command.SetOut(output)
	command.Flags().Bool("json", jsonOutput, "")
	return command
}

func TestInspectFiltersConnectionsByPID(t *testing.T) {
	var output bytes.Buffer
	scanner := &fakeScanner{connections: []models.Connection{
		{Protocol: "tcp", State: "LISTEN", LocalAddr: "127.0.0.1", LocalPort: 8080, PID: 42, ProcessName: "server"},
		{Protocol: "udp", LocalAddr: "*", LocalPort: 5353, PID: 99},
		{Protocol: "tcp", LocalAddr: "*", LocalPort: 9000},
	}}
	manager := fakeManager{process: models.Process{PID: 42, Name: "server", User: "alice"}}
	if err := runInspectCommand(inspectTestCommand(&output, false), "42", manager, scanner); err != nil {
		t.Fatal(err)
	}
	if scanner.listCalls != 1 || scanner.findCalls != 0 {
		t.Errorf("scanner calls = List:%d FindByPort:%d", scanner.listCalls, scanner.findCalls)
	}
	if !strings.Contains(output.String(), "PROCESS\n") || !strings.Contains(output.String(), "LOCAL") || !strings.Contains(output.String(), "PORT") || !strings.Contains(output.String(), "127.0.0.1") || !strings.Contains(output.String(), "8080") || strings.Contains(output.String(), "5353") || strings.Contains(output.String(), "9000") {
		t.Errorf("inspect output = %q", output.String())
	}
}

func TestInspectJSONNoConnections(t *testing.T) {
	var output bytes.Buffer
	manager := fakeManager{process: models.Process{PID: 42, Name: "server"}}
	if err := runInspectCommand(inspectTestCommand(&output, true), "42", manager, &fakeScanner{}); err != nil {
		t.Fatal(err)
	}
	var result inspectResult
	if err := json.Unmarshal(output.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Process.PID != 42 || result.Connections == nil || len(result.Connections) != 0 {
		t.Errorf("inspect JSON = %#v", result)
	}
}

func TestInspectRejectsInvalidPIDWithoutScanning(t *testing.T) {
	for _, pid := range []string{"0", "-1", "abc"} {
		t.Run(pid, func(t *testing.T) {
			var output bytes.Buffer
			scanner := &fakeScanner{}
			if err := runInspectCommand(inspectTestCommand(&output, false), pid, fakeManager{}, scanner); err == nil || !strings.Contains(err.Error(), "invalid PID") {
				t.Errorf("invalid PID error = %v", err)
			}
			if scanner.listCalls != 0 || output.Len() != 0 {
				t.Errorf("invalid PID scanned or wrote output")
			}
		})
	}
}

func TestInspectErrorsDoNotWriteOutput(t *testing.T) {
	for _, test := range []struct {
		name    string
		manager fakeManager
		scanner *fakeScanner
	}{
		{"missing process", fakeManager{findErr: errors.New("missing")}, &fakeScanner{}},
		{"scanner error", fakeManager{process: models.Process{PID: 42}}, &fakeScanner{listErr: errors.New("ss unavailable")}},
	} {
		t.Run(test.name, func(t *testing.T) {
			var output bytes.Buffer
			if err := runInspectCommand(inspectTestCommand(&output, true), "42", test.manager, test.scanner); err == nil {
				t.Error("expected error")
			}
			if output.Len() != 0 {
				t.Errorf("partial JSON output = %q", output.String())
			}
		})
	}
}
