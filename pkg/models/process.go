package models

type Process struct {
	PID     int    `json:"pid"`
	Name    string `json:"name"`
	Command string `json:"command,omitempty"`
	User    string `json:"user,omitempty"`
}
