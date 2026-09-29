package port

import "github.com/DemonAcolyte/portman/pkg/models"

type Scanner interface {
	List() ([]models.Connection, error)
	FindByPort(port int) ([]models.Connection, error)
}
