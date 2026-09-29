package process

import (
	"os"

	"github.com/DemonAcolyte/portman/pkg/models"
)

// Candidate identifies a process observed for interactive termination.
type Candidate struct {
	Process   models.Process
	StartTime uint64
	pidfd     *os.File
}

// Close releases a candidate's pinned process handle, if one exists.
func (c Candidate) Close() error {
	if c.pidfd != nil {
		return c.pidfd.Close()
	}
	return nil
}

// Terminator lists targets and signals the selected process without relying on
// a numeric PID alone after selection.
type Terminator interface {
	ListCandidates() ([]Candidate, error)
	Terminate(Candidate) error
}
