//go:build linux

package port

import (
	"fmt"
	"os/exec"

	"github.com/DemonAcolyte/portman/pkg/models"
)

type commandRunner func() ([]byte, error)

type LinuxScanner struct {
	run commandRunner
}

// NewScanner returns port scanner for current platform.
func NewScanner() *LinuxScanner {
	return NewLinuxScanner()
}

func NewLinuxScanner() *LinuxScanner {
	return &LinuxScanner{run: runSS}
}

func (s *LinuxScanner) List() ([]models.Connection, error) {
	output, err := s.run()
	if err != nil {
		return nil, fmt.Errorf("run ss: %w", err)
	}

	connections, err := parseSSOutput(string(output))
	if err != nil {
		return nil, fmt.Errorf("parse ss output: %w", err)
	}

	return connections, nil
}

func runSS() ([]byte, error) {
	return exec.Command("ss", "-tulpn").Output()
}

func (s *LinuxScanner) FindByPort(portNumber int) ([]models.Connection, error) {
	if portNumber < 1 || portNumber > 65535 {
		return nil, fmt.Errorf("invalid port: %d", portNumber)
	}

	connections, err := s.List()
	if err != nil {
		return nil, err
	}

	matches := make([]models.Connection, 0)

	for _, connection := range connections {
		if connection.LocalPort == portNumber {
			matches = append(matches, connection)
		}
	}
	return matches, nil
}
