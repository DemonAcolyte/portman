package port

import "testing"

func TestParseSSOutput(t *testing.T) {
	output := `Netid State  Recv-Q Send-Q Local Address:Port Peer Address:PortProcess
tcp   LISTEN 0      4096   127.0.0.1:8080      0.0.0.0:*    users:(("server",pid=42,fd=3))
udp   UNCONN 0      0      [::]:5353           [::]:*       
tcp   LISTEN 0      0      *:443                *:*          
invalid row
`

	connections, err := parseSSOutput(output)
	if err != nil {
		t.Fatalf("parseSSOutput() error = %v", err)
	}
	if len(connections) != 3 {
		t.Fatalf("len(connections) = %d, want 3", len(connections))
	}

	first := connections[0]
	if first.Protocol != "tcp" || first.State != "LISTEN" || first.LocalAddr != "127.0.0.1" || first.LocalPort != 8080 || first.RemotePort != 0 || first.PID != 42 || first.ProcessName != "server" {
		t.Errorf("first connection = %#v", first)
	}
	if connections[1].LocalAddr != "::" || connections[1].LocalPort != 5353 {
		t.Errorf("IPv6 connection = %#v", connections[1])
	}
	if connections[2].LocalAddr != "*" || connections[2].LocalPort != 443 {
		t.Errorf("wildcard connection = %#v", connections[2])
	}
}

func TestParseEndpoint(t *testing.T) {
	tests := []struct {
		input    string
		wantHost string
		wantPort int
		wantErr  bool
	}{
		{"0.0.0.0:80", "0.0.0.0", 80, false},
		{"[::1]:443", "::1", 443, false},
		{"*:*", "*", 0, false},
		{"not-an-endpoint", "", 0, true},
		{"*:65536", "", 0, true},
	}

	for _, test := range tests {
		t.Run(test.input, func(t *testing.T) {
			host, port, err := parseEndpoint(test.input)
			if (err != nil) != test.wantErr {
				t.Fatalf("parseEndpoint() error = %v, wantErr %t", err, test.wantErr)
			}
			if host != test.wantHost || port != test.wantPort {
				t.Errorf("parseEndpoint() = (%q, %d), want (%q, %d)", host, port, test.wantHost, test.wantPort)
			}
		})
	}
}
