package cmd

import (
	"bytes"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/DemonAcolyte/portman/internal/process"
	"github.com/DemonAcolyte/portman/pkg/models"
)

type fakeTerminator struct {
	candidates []process.Candidate
	listErr    error
	signalErr  error
	signaled   []process.Candidate
}

func (f *fakeTerminator) ListCandidates() ([]process.Candidate, error) {
	return f.candidates, f.listErr
}

func (f *fakeTerminator) Terminate(candidate process.Candidate) error {
	f.signaled = append(f.signaled, candidate)
	return f.signalErr
}

func testCandidates() []process.Candidate {
	return []process.Candidate{
		{Process: models.Process{PID: 0, Name: "invalid"}, StartTime: 1},
		{Process: models.Process{PID: 1, Name: "init"}, StartTime: 1},
		{Process: models.Process{PID: 424242, Name: "dev-server", Command: "npm run dev"}, StartTime: 123},
		{Process: models.Process{PID: 424243, Name: "other"}, StartTime: 456},
	}
}

func TestRunKillSelectAndConfirm(t *testing.T) {
	fake := &fakeTerminator{candidates: testCandidates()}
	var output bytes.Buffer
	if err := runKill(strings.NewReader("1\ny\n"), &output, fake, nil, true); err != nil {
		t.Fatal(err)
	}
	if len(fake.signaled) != 1 || fake.signaled[0].Process.PID != 424242 || fake.signaled[0].StartTime != 123 {
		t.Errorf("signaled = %#v", fake.signaled)
	}
	if strings.Contains(output.String(), "PID 0") || strings.Contains(output.String(), "PID 1 ") || !strings.Contains(output.String(), "SIGTERM sent to PID 424242") {
		t.Errorf("output = %q", output.String())
	}
}

func TestRunKillEscapesUntrustedProcessText(t *testing.T) {
	fake := &fakeTerminator{candidates: []process.Candidate{{
		Process:   models.Process{PID: 424242, Name: "dev\nFake prompt\x1b[2J", Command: "npm\r[y/N]: \x1b[0m"},
		StartTime: 123,
	}}}
	var output bytes.Buffer
	if err := runKill(strings.NewReader("1\nn\n"), &output, fake, nil, true); err != nil {
		t.Fatal(err)
	}
	got := output.String()
	if strings.ContainsAny(got, "\r\x1b") || strings.Contains(got, "dev\nFake prompt") || !strings.Contains(got, `\x1b`) || !strings.Contains(got, `\nFake prompt`) {
		t.Errorf("unsafe process text in terminal output: %q", got)
	}
	if len(fake.signaled) != 0 {
		t.Error("denied confirmation signaled target")
	}
}

func TestRunKillCancellation(t *testing.T) {
	for _, test := range []struct {
		name  string
		input string
	}{
		{"selection blank", "\n"},
		{"selection q", "q\n"},
		{"selection EOF", ""},
		{"selection partial EOF", "1"},
		{"confirmation default no", "1\n\n"},
		{"confirmation no", "1\nn\n"},
		{"confirmation uppercase", "1\nY\n"},
		{"confirmation EOF", "1\n"},
		{"confirmation partial EOF", "1\ny"},
	} {
		t.Run(test.name, func(t *testing.T) {
			fake := &fakeTerminator{candidates: testCandidates()}
			var output bytes.Buffer
			if err := runKill(strings.NewReader(test.input), &output, fake, nil, true); err != nil {
				t.Fatal(err)
			}
			if len(fake.signaled) != 0 || !strings.Contains(output.String(), "Cancelled; no signal sent.") {
				t.Errorf("signal calls = %d, output = %q", len(fake.signaled), output.String())
			}
		})
	}
}

func TestRunKillRejectsInvalidSelection(t *testing.T) {
	for _, input := range []string{"0\ny\n", "3\ny\n", "abc\ny\n", "-1\ny\n"} {
		fake := &fakeTerminator{candidates: testCandidates()}
		if err := runKill(strings.NewReader(input), &bytes.Buffer{}, fake, nil, true); err == nil {
			t.Errorf("input %q: expected invalid selection error", input)
		}
		if len(fake.signaled) != 0 {
			t.Errorf("input %q: unexpectedly signaled", input)
		}
	}
}

func TestRunKillManagerErrors(t *testing.T) {
	for _, test := range []struct {
		name string
		fake *fakeTerminator
	}{
		{"list error", &fakeTerminator{listErr: errors.New("denied")}},
		{"signal error", &fakeTerminator{candidates: testCandidates(), signalErr: errors.New("permission denied")}},
	} {
		t.Run(test.name, func(t *testing.T) {
			var output bytes.Buffer
			if err := runKill(strings.NewReader("1\ny\n"), &output, test.fake, nil, true); err == nil {
				t.Error("expected error")
			}
		})
	}
}

func TestRunKillNoCandidates(t *testing.T) {
	var output bytes.Buffer
	if err := runKill(strings.NewReader("1\ny\n"), &output, &fakeTerminator{candidates: testCandidates()[:2]}, nil, true); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "No processes available") {
		t.Errorf("output = %q", output.String())
	}
}

func TestRunKillCommandRejectsNonTerminal(t *testing.T) {
	command := &cobra.Command{}
	command.SetIn(strings.NewReader("1\ny\n"))
	command.SetOut(&bytes.Buffer{})
	fake := &fakeTerminator{candidates: testCandidates()}
	if err := runKillCommand(command, fake, nil, func(int) bool { return true }); err == nil {
		t.Error("expected non-terminal error")
	}
	if len(fake.signaled) != 0 {
		t.Error("non-interactive input signaled process")
	}
	input, err := os.CreateTemp(t.TempDir(), "input")
	if err != nil {
		t.Fatal(err)
	}
	defer input.Close()
	output, err := os.CreateTemp(t.TempDir(), "output")
	if err != nil {
		t.Fatal(err)
	}
	defer output.Close()
	command.SetIn(input)
	command.SetOut(output)
	if err := runKillCommand(command, fake, nil, func(int) bool { return false }); err == nil {
		t.Error("expected non-terminal error for regular files")
	}
}

func TestRunKillCommandInteractiveCancellation(t *testing.T) {
	input, err := os.CreateTemp(t.TempDir(), "input")
	if err != nil {
		t.Fatal(err)
	}
	defer input.Close()
	if _, err := input.WriteString("q\n"); err != nil {
		t.Fatal(err)
	}
	if _, err := input.Seek(0, 0); err != nil {
		t.Fatal(err)
	}
	output, err := os.CreateTemp(t.TempDir(), "output")
	if err != nil {
		t.Fatal(err)
	}
	defer output.Close()
	command := &cobra.Command{}
	command.SetIn(input)
	command.SetOut(output)
	command.Flags().Bool("all", true, "")
	fake := &fakeTerminator{candidates: testCandidates()}
	if err := runKillCommand(command, fake, nil, func(int) bool { return true }); err != nil {
		t.Fatal(err)
	}
	if len(fake.signaled) != 0 {
		t.Error("cancellation signaled process")
	}
}

func TestRunKillOnlyShowsLoopbackOwnersWithPorts(t *testing.T) {
	fake := &fakeTerminator{candidates: testCandidates()}
	scanner := &fakeScanner{connections: []models.Connection{
		{LocalAddr: "127.0.0.1", LocalPort: 5173, PID: 424242},
		{LocalAddr: "127.0.0.1", LocalPort: 5173, PID: 424242},
		{LocalAddr: "::1", LocalPort: 3000, PID: 424242},
		{LocalAddr: "0.0.0.0", LocalPort: 8080, PID: 424243},
		{LocalAddr: "127.0.0.1", LocalPort: 80}, // PID unavailable; never offer unknown owner.
	}}
	var output bytes.Buffer
	if err := runKill(strings.NewReader("1\ny\n"), &output, fake, scanner, false); err != nil {
		t.Fatal(err)
	}
	if len(fake.signaled) != 1 || fake.signaled[0].Process.PID != 424242 || scanner.listCalls != 2 {
		t.Errorf("signaled = %#v, scans = %d", fake.signaled, scanner.listCalls)
	}
	got := output.String()
	if !strings.Contains(got, "PORT(S): 3000,5173") || !strings.Contains(got, "#  PORT(S)") || strings.Contains(got, "PID 424243") || strings.Contains(got, "PID 0") {
		t.Errorf("loopback selector output = %q", got)
	}
}

func TestRunKillLayoutTruncatesLongCommandsAndPorts(t *testing.T) {
	fake := &fakeTerminator{candidates: []process.Candidate{{
		Process:   models.Process{PID: 424242, Name: "dev-server", Command: strings.Repeat("very-long-command ", 12)},
		StartTime: 123,
	}}}
	scanner := &fakeScanner{connections: []models.Connection{
		{LocalAddr: "127.0.0.1", LocalPort: 3000, PID: 424242},
		{LocalAddr: "127.0.0.1", LocalPort: 5173, PID: 424242},
		{LocalAddr: "127.0.0.1", LocalPort: 6000, PID: 424242},
		{LocalAddr: "::1", LocalPort: 7000, PID: 424242},
	}}
	var output bytes.Buffer
	if err := runKill(strings.NewReader("q\n"), &output, fake, scanner, false); err != nil {
		t.Fatal(err)
	}
	got := output.String()
	if !strings.Contains(got, "Localhost processes (1)") || !strings.Contains(got, "#  PORT(S)") || !strings.Contains(got, "3000,5173 (+2 more)") || !strings.Contains(got, "Choose # (q to cancel):") {
		t.Errorf("layout missing expected fields: %q", got)
	}
	if strings.Contains(got, strings.Repeat("very-long-command ", 12)) || !strings.Contains(got, "...") || scanner.listCalls != 1 || len(fake.signaled) != 0 {
		t.Errorf("layout failed to truncate or cancellation signaled: %q", got)
	}
}

func TestRunKillNoVisibleLoopbackPIDDoesNotListProcesses(t *testing.T) {
	fake := &fakeTerminator{listErr: errors.New("process listing should not run")}
	scanner := &fakeScanner{connections: []models.Connection{
		{LocalAddr: "127.0.0.1", LocalPort: 5173},
		{LocalAddr: "0.0.0.0", LocalPort: 8080, PID: 424242},
	}}
	var output bytes.Buffer
	if err := runKill(strings.NewReader("1\ny\n"), &output, fake, scanner, false); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "visible PIDs") || !strings.Contains(output.String(), "--all") || len(fake.signaled) != 0 {
		t.Errorf("output = %q, signaled = %#v", output.String(), fake.signaled)
	}
}

type scriptedScanner struct {
	scans [][]models.Connection
	count int
	err   error
}

func (s *scriptedScanner) List() ([]models.Connection, error) {
	s.count++
	if s.err != nil {
		return nil, s.err
	}
	return s.scans[min(s.count-1, len(s.scans)-1)], nil
}

func (s *scriptedScanner) FindByPort(int) ([]models.Connection, error) {
	return nil, nil
}

func TestRunKillRechecksPortOwnershipBeforeSignal(t *testing.T) {
	fake := &fakeTerminator{candidates: testCandidates()}
	scanner := &scriptedScanner{scans: [][]models.Connection{
		{{LocalAddr: "127.0.0.1", LocalPort: 5173, PID: 424242}},
		{{LocalAddr: "127.0.0.1", LocalPort: 5173, PID: 424243}},
	}}
	var output bytes.Buffer
	if err := runKill(strings.NewReader("1\ny\n"), &output, fake, scanner, false); err == nil || !strings.Contains(err.Error(), "no longer owns") {
		t.Errorf("port ownership changed, error = %v", err)
	}
	if len(fake.signaled) != 0 || scanner.count != 2 {
		t.Errorf("stale selection signaled = %#v; scans = %d", fake.signaled, scanner.count)
	}
}

func TestRunKillAllSkipsPortScanner(t *testing.T) {
	fake := &fakeTerminator{candidates: testCandidates()}
	scanner := &fakeScanner{listErr: errors.New("scanner should not run")}
	var output bytes.Buffer
	if err := runKill(strings.NewReader("2\nn\n"), &output, fake, scanner, true); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "PID 424243") || scanner.listCalls != 0 || len(fake.signaled) != 0 {
		t.Errorf("--all output = %q, scans = %d", output.String(), scanner.listCalls)
	}
}

func TestRunKillPortScanErrorDoesNotSignal(t *testing.T) {
	fake := &fakeTerminator{candidates: testCandidates()}
	scanner := &fakeScanner{listErr: errors.New("ss missing")}
	if err := runKill(strings.NewReader("1\ny\n"), &bytes.Buffer{}, fake, scanner, false); err == nil {
		t.Error("expected scanner error")
	}
	if len(fake.signaled) != 0 {
		t.Error("scanner failure signaled process")
	}
}
