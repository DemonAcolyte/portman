//go:build linux

package process

import (
	"errors"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"

	"github.com/DemonAcolyte/portman/pkg/models"
)

type LinuxManager struct{}

// NewManager returns process manager for current platform.
func NewManager() *LinuxManager {
	return NewLinuxManager()
}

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
		return models.Process{}, fmt.Errorf("invalid PID: %d", pid)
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
	processUser, err := readProcessUser(processDir)
	if err != nil {
		return models.Process{}, err
	}

	return models.Process{
		PID:     pid,
		Name:    name,
		Command: command,
		User:    processUser,
	}, nil
}

func readProcessUser(processDir string) (string, error) {
	info, err := os.Stat(processDir)
	if err != nil {
		return "", err
	}

	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return "", fmt.Errorf("read owner for %s", processDir)
	}

	uid := strconv.FormatUint(uint64(stat.Uid), 10)
	account, err := user.LookupId(uid)
	if err != nil {
		return uid, nil
	}

	return account.Username, nil
}

func (m *LinuxManager) Kill(pid int) error {
	if pid <= 1 {
		return fmt.Errorf("refusing to kill PID %d", pid)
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

func (m *LinuxManager) ListCandidates() ([]Candidate, error) {
	processes, err := m.List()
	if err != nil {
		return nil, err
	}

	candidates := make([]Candidate, 0, len(processes))
	for _, item := range processes {
		if item.PID <= 1 || item.PID == os.Getpid() {
			continue
		}
		candidate, err := captureCandidate(item.PID, openCandidatePidfd, readProcess, readProcessStartTime, pidfdAlive)
		if err != nil {
			if errors.Is(err, unix.ENOSYS) || errors.Is(err, unix.EMFILE) || errors.Is(err, unix.ENFILE) {
				for _, pinned := range candidates {
					pinned.Close()
				}
				return nil, fmt.Errorf("pin PID %d: %w", item.PID, err)
			}
			continue
		}
		candidates = append(candidates, candidate)
	}
	return candidates, nil
}

func openCandidatePidfd(pid int) (*os.File, error) {
	fd, err := unix.PidfdOpen(pid, 0)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(fd), fmt.Sprintf("pidfd:%d", pid)), nil
}

func captureCandidate(pid int, open func(int) (*os.File, error), read func(int) (models.Process, error), readStart func(int) (uint64, error), alive func(int) bool) (Candidate, error) {
	handle, err := open(pid)
	if err != nil {
		return Candidate{}, err
	}
	keepHandle := false
	defer func() {
		if !keepHandle {
			handle.Close()
		}
	}()

	before, err := readStart(pid)
	if err != nil {
		return Candidate{}, err
	}
	current, err := read(pid)
	if err != nil {
		return Candidate{}, err
	}
	after, err := readStart(pid)
	if err != nil || current.PID != pid || before != after || before == 0 || !alive(int(handle.Fd())) {
		return Candidate{}, fmt.Errorf("PID %d changed or exited while listing", pid)
	}
	keepHandle = true
	return Candidate{Process: current, StartTime: after, pidfd: handle}, nil
}

func pidfdAlive(fd int) bool {
	fds := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}
	_, err := unix.Poll(fds, 0)
	return err == nil && fds[0].Revents == 0
}

func (m *LinuxManager) Terminate(candidate Candidate) error {
	return terminateCandidate(candidate, readProcessStartTime, func(fd int) error {
		return unix.PidfdSendSignal(fd, unix.SIGTERM, nil, 0)
	})
}

func terminateCandidate(candidate Candidate, startTimeForPID func(int) (uint64, error), signal func(int) error) error {
	pid := candidate.Process.PID
	if pid <= 1 || pid == os.Getpid() || candidate.StartTime == 0 || candidate.pidfd == nil {
		return fmt.Errorf("invalid termination target PID %d", pid)
	}

	startTime, err := startTimeForPID(pid)
	if err != nil {
		return fmt.Errorf("recheck PID %d: %w", pid, err)
	}
	if startTime != candidate.StartTime {
		return fmt.Errorf("PID %d changed since selection; refusing to terminate", pid)
	}
	if err := signal(int(candidate.pidfd.Fd())); err != nil {
		return fmt.Errorf("send SIGTERM to PID %d: %w", pid, err)
	}
	return nil
}

func readProcessStartTime(pid int) (uint64, error) {
	stat, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "stat"))
	if err != nil {
		return 0, err
	}
	return parseProcessStartTime(string(stat))
}

func parseProcessStartTime(stat string) (uint64, error) {
	endName := strings.LastIndex(stat, ") ")
	if endName < 0 {
		return 0, fmt.Errorf("invalid /proc stat: missing process name")
	}
	// Fields after the process name start with state (field 3). Start time is field 22.
	fields := strings.Fields(stat[endName+2:])
	if len(fields) < 20 {
		return 0, fmt.Errorf("invalid /proc stat: missing start time")
	}
	startTime, err := strconv.ParseUint(fields[19], 10, 64)
	if err != nil || startTime == 0 {
		return 0, fmt.Errorf("invalid /proc stat start time %q", fields[19])
	}
	return startTime, nil
}
