//go:build !linux

package port

import (
	"fmt"

	"github.com/DemonAcolyte/portman/pkg/models"
)

// UnsupportedScanner reports that port inspection requires Linux.
type UnsupportedScanner struct{}

func NewScanner() *UnsupportedScanner {
	return &UnsupportedScanner{}
}

func (s *UnsupportedScanner) List() ([]models.Connection, error) {
	return nil, unsupportedPlatformError()
}

func (s *UnsupportedScanner) FindByPort(int) ([]models.Connection, error) {
	return nil, unsupportedPlatformError()
}

func unsupportedPlatformError() error {
	return fmt.Errorf("port scanning is supported only on Linux")
}
