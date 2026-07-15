package models

// Connection models breh
// pede ma use through models.Connection
type Connection struct {
	Protocol    string `json:"protocol"`
	LocalAddr   string `json:"local_address"`
	LocalPort   int    `json:"local_port"`
	RemoteAddr  string `json:"remote_address"`
	RemotePort  int    `json:"remote_port"`
	State       string `json:"state"`
	PID         int    `json:"pid,omitempty"`
	ProcessName string `json:"process_name"`
}
