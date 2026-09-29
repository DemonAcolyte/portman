//go:build linux

package process

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/DemonAcolyte/portman/pkg/models"
)

func TestLinuxManagerFindByPIDRejectsInvalidPID(t *testing.T) {
	manager := NewLinuxManager()
	if _, err := manager.FindByPID(0); err == nil {
		t.Error("FindByPID(0) error = nil, want error")
	}
}

func TestReadCurrentProcessIncludesOwner(t *testing.T) {
	process, err := readProcess(os.Getpid())
	if err != nil {
		t.Fatalf("readProcess() error = %v", err)
	}
	if process.PID != os.Getpid() || process.Name == "" || process.User == "" {
		t.Errorf("readProcess() = %#v, want PID, name, and user", process)
	}
}

func TestParseProcessStartTime(t *testing.T) {
	fields := make([]string, 20)
	for index := range fields {
		fields[index] = "0"
	}
	fields[0] = "S"
	fields[19] = "987654"
	stat := fmt.Sprintf("123 (dev ) server) %s", strings.Join(fields, " "))
	got, err := parseProcessStartTime(stat)
	if err != nil || got != 987654 {
		t.Errorf("parseProcessStartTime() = %d, %v", got, err)
	}
	for _, bad := range []string{"123 invalid", "123 (worker) S", strings.Replace(stat, "987654", "not-a-number", 1)} {
		if _, err := parseProcessStartTime(bad); err == nil {
			t.Errorf("parseProcessStartTime(%q) error = nil", bad)
		}
	}
}

func TestReadCurrentProcessStartTime(t *testing.T) {
	startTime, err := readProcessStartTime(os.Getpid())
	if err != nil || startTime == 0 {
		t.Errorf("readProcessStartTime() = %d, %v", startTime, err)
	}
}

func TestTerminateCandidateNeverSignalsWrongTarget(t *testing.T) {
	for _, test := range []struct {
		name       string
		pid        int
		startTime  uint64
		hasHandle  bool
		readErr    error
		actualTime uint64
		signalErr  error
		wantSignal bool
	}{
		{name: "PID zero", pid: 0, startTime: 123, hasHandle: true},
		{name: "PID one", pid: 1, startTime: 123, hasHandle: true},
		{name: "self", pid: os.Getpid(), startTime: 123, hasHandle: true},
		{name: "missing identity", pid: 424242, hasHandle: true},
		{name: "missing pidfd", pid: 424242, startTime: 123},
		{name: "process disappeared", pid: 424242, startTime: 123, hasHandle: true, readErr: errors.New("missing")},
		{name: "PID reused", pid: 424242, startTime: 123, hasHandle: true, actualTime: 456},
		{name: "signal denied", pid: 424242, startTime: 123, hasHandle: true, actualTime: 123, signalErr: errors.New("permission denied"), wantSignal: true},
		{name: "success", pid: 424242, startTime: 123, hasHandle: true, actualTime: 123, wantSignal: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			candidate := Candidate{Process: models.Process{PID: test.pid}, StartTime: test.startTime}
			if test.hasHandle {
				read, write, err := os.Pipe()
				if err != nil {
					t.Fatal(err)
				}
				defer read.Close()
				defer write.Close()
				candidate.pidfd = read
			}
			signals := 0
			err := terminateCandidate(candidate,
				func(int) (uint64, error) { return test.actualTime, test.readErr },
				func(fd int) error {
					signals++
					if candidate.pidfd == nil || fd != int(candidate.pidfd.Fd()) {
						t.Errorf("fd = %d", fd)
					}
					return test.signalErr
				},
			)
			if (err == nil) != (test.name == "success") {
				t.Errorf("terminateCandidate() error = %v", err)
			}
			if (signals == 1) != test.wantSignal {
				t.Errorf("signals = %d, wantSignal = %t", signals, test.wantSignal)
			}
		})
	}
}

func TestTerminateSameTickPIDReuseUsesPinnedHandle(t *testing.T) {
	oldRead, oldWrite, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer oldRead.Close()
	defer oldWrite.Close()
	newRead, newWrite, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer newRead.Close()
	defer newWrite.Close()

	candidate := Candidate{Process: models.Process{PID: 424242}, StartTime: 123, pidfd: oldRead}
	err = terminateCandidate(candidate, func(int) (uint64, error) { return 123, nil }, func(fd int) error {
		if fd != int(oldRead.Fd()) || fd == int(newRead.Fd()) {
			t.Errorf("signaled fd %d, want pinned fd %d", fd, oldRead.Fd())
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestCaptureCandidateRejectsExitedPidfdEvenWithSameStartTime(t *testing.T) {
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer write.Close()
	checks := 0
	candidate, err := captureCandidate(424242,
		func(int) (*os.File, error) { return read, nil },
		func(int) (models.Process, error) { return models.Process{PID: 424242, Name: "reused"}, nil },
		func(int) (uint64, error) { checks++; return 123, nil },
		func(int) bool { return false }, // The pinned process exited; numeric PID has been reused.
	)
	if err == nil || candidate.pidfd != nil || checks != 2 {
		t.Errorf("captureCandidate() = %#v, %v; start checks = %d", candidate, err, checks)
	}
	if _, err := read.Stat(); !errors.Is(err, os.ErrClosed) {
		t.Errorf("rejected candidate leaked pidfd: %v", err)
	}
}

func TestCaptureCandidateRetainsHandleUntilClosed(t *testing.T) {
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer write.Close()
	candidate, err := captureCandidate(424242,
		func(int) (*os.File, error) { return read, nil },
		func(int) (models.Process, error) { return models.Process{PID: 424242, Name: "server"}, nil },
		func(int) (uint64, error) { return 123, nil },
		func(fd int) bool { return fd == int(read.Fd()) },
	)
	if err != nil {
		t.Fatal(err)
	}
	if candidate.pidfd != read || candidate.StartTime != 123 {
		t.Errorf("candidate = %#v", candidate)
	}
	if _, err := read.Stat(); err != nil {
		t.Errorf("pinned pidfd closed too early: %v", err)
	}
	if err := candidate.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := read.Stat(); !errors.Is(err, os.ErrClosed) {
		t.Errorf("candidate pidfd was not closed: %v", err)
	}
}
