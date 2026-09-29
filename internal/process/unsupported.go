//go:build !linux

package process

import (
	"fmt"

	"github.com/DemonAcolyte/portman/pkg/models"
)

// UnsupportedManager reports that process inspection requires Linux.
type UnsupportedManager struct{}

func NewManager() *UnsupportedManager {
	return &UnsupportedManager{}
}

func (m *UnsupportedManager) List() ([]models.Process, error) {
	return nil, unsupportedPlatformError()
}

func (m *UnsupportedManager) FindByPID(int) (models.Process, error) {
	return models.Process{}, unsupportedPlatformError()
}

func (m *UnsupportedManager) Kill(int) error {
	return unsupportedPlatformError()
}

func (m *UnsupportedManager) ListCandidates() ([]Candidate, error) {
	return nil, unsupportedPlatformError()
}

func (m *UnsupportedManager) Terminate(Candidate) error {
	return unsupportedPlatformError()
}

func unsupportedPlatformError() error {
	return fmt.Errorf("process management is supported only on Linux")
}
