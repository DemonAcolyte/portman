//go:build linux

package port

import (
	"errors"
	"testing"
)

func TestLinuxScannerFindByPort(t *testing.T) {
	scanner := &LinuxScanner{run: func() ([]byte, error) {
		return []byte("tcp LISTEN 0 0 127.0.0.1:65535 0.0.0.0:*\n"), nil
	}}

	connections, err := scanner.FindByPort(65535)
	if err != nil {
		t.Fatalf("FindByPort() error = %v", err)
	}
	if len(connections) != 1 || connections[0].LocalPort != 65535 {
		t.Errorf("FindByPort() = %#v, want one port 65535 connection", connections)
	}
}

func TestLinuxScannerFindByPortRejectsInvalidPorts(t *testing.T) {
	scanner := NewLinuxScanner()
	for _, port := range []int{0, -1, 65536} {
		if _, err := scanner.FindByPort(port); err == nil {
			t.Errorf("FindByPort(%d) error = nil, want error", port)
		}
	}
}

func TestLinuxScannerListWrapsCommandError(t *testing.T) {
	scanner := &LinuxScanner{run: func() ([]byte, error) { return nil, errors.New("missing ss") }}
	if _, err := scanner.List(); err == nil {
		t.Error("List() error = nil, want error")
	}
}
