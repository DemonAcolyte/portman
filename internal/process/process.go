package process

import "portman/pkg/models"

// Interface
type Manager interface {
	List() ([]models.Process, error)
	FindByPID(pid int) (models.Process, error)
	Kill(pid int) error
}
