package port

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/DemonAcolyte/portman/pkg/models"
)

var (
	pidPattern         = regexp.MustCompile(`pid=(\d+)`)
	processNamePattern = regexp.MustCompile(`\(\("([^"]+)"`)
)

func parseSSOutput(output string) ([]models.Connection, error) {
	lines := strings.Split(output, "\n")
	connections := make([]models.Connection, 0)

	for _, line := range lines {
		fields := strings.Fields(line)
		if len(fields) < 6 || fields[0] == "Netid" {
			continue
		}

		localAddr, localPort, err := parseEndpoint(fields[4])
		if err != nil {
			continue
		}
		remoteAddr, remotePort, err := parseEndpoint(fields[5])
		if err != nil {
			continue
		}

		connection := models.Connection{
			Protocol:   fields[0],
			State:      fields[1],
			LocalAddr:  localAddr,
			LocalPort:  localPort,
			RemoteAddr: remoteAddr,
			RemotePort: remotePort,
		}
		processDetails := strings.Join(fields[6:], " ")
		if match := pidPattern.FindStringSubmatch(processDetails); len(match) == 2 {
			connection.PID, _ = strconv.Atoi(match[1])
		}
		if match := processNamePattern.FindStringSubmatch(processDetails); len(match) == 2 {
			connection.ProcessName = match[1]
		}

		connections = append(connections, connection)
	}

	return connections, nil
}

func parseEndpoint(endpoint string) (string, int, error) {
	if endpoint == "" {
		return "", 0, fmt.Errorf("empty endpoint")
	}

	separator := strings.LastIndex(endpoint, ":")
	if separator < 0 {
		return "", 0, fmt.Errorf("endpoint %q has no port", endpoint)
	}

	host := strings.Trim(endpoint[:separator], "[]")
	portText := endpoint[separator+1:]
	if portText == "*" {
		return host, 0, nil
	}

	port, err := strconv.Atoi(portText)
	if err != nil || port < 0 || port > 65535 {
		return "", 0, fmt.Errorf("invalid endpoint port %q", portText)
	}

	return host, port, nil
}
