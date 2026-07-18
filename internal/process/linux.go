package process

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"portman/pkg/models"
)

type LinuxManager struct{}

func NewLinuxManager() *LinuxManager {
	return &LinuxManager{}
}

func (m *LinuxManager) List() ([]models.Process, error) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil, fmt.Errorf("read /proc: %w", err)
	}

	processes := make([]models.Process, 0) // This makes a slice of process

	for _, entry := range entries {
		pid, err := strconv.Atoi(entry.Name())
		if err != nil || !entry.IsDir() {
			continue
		}
		process, err := readProcess(pid)
		if err != nil {
			continue
		}
		processes = append(processes, process)
	}

	sort.Slice(processes, func(i, j int) bool {
		return processes[i].PID < processes[j].PID
	})

	return processes, nil
}

func (m *LinuxManager) FindByPID(pid int) (models.Process, error) {
	if pid <= 0 {
		return models.Process{}, nil
	}
	process, err := readProcess(pid)
	if err != nil {
		return models.Process{}, fmt.Errorf("find process %d: %w", pid, err)
	}
	return process, nil
}

func readProcess(pid int) (models.Process, error) {
	processDir := filepath.Join("/proc", strconv.Itoa(pid))

	nameBytes, err := os.ReadFile(filepath.Join(processDir, "comm"))
	if err != nil {
		return models.Process{}, err
	}

	cmdlineBytes, err := os.ReadFile(filepath.Join(processDir, "cmdline"))
	if err != nil {
		return models.Process{}, err
	}
	name := strings.TrimSpace(string(nameBytes))
	command := strings.TrimSpace(strings.ReplaceAll(string(cmdlineBytes), "\x00", " "))

	// returns an array of structs type Process
	return models.Process{
		PID:     pid,
		Name:    name,
		Command: command,
	}, nil
}

func (m *LinuxManager) Kill(pid int) error {
	if pid <= 1 {
		return fmt.Errorf("refusing to kill PID %d: %w", pid)
	}

	process, err := os.FindProcess(pid)
	if err != nil {
		return fmt.Errorf("find process %d: %w", pid, err)
	}

	if err := process.Kill(); err != nil {
		return fmt.Errorf("kill process %d: %w", pid, err)
	}

	return nil
}
