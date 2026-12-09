package remoteserver

import (
	"reflect"
	"testing"
)

// procTCPLine formats one /proc/net/tcp{,6} row.
func procTCPLine(local, state, inode string) string {
	return "   0: " + local + " 00000000:0000 " + state +
		" 00000000:00000000 00:00000000 00000000     0        0 " + inode +
		" 1 0000000000000000 100 0 0 10 0"
}

func TestParseProcNetTCPIPv4(t *testing.T) {
	data := "  sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode\n" +
		procTCPLine("0100007F:1F90", "0A", "12345") + "\n" +
		procTCPLine("00000000:0CEA", "01", "999") + "\n"

	got := parseProcNetTCP([]byte(data), false)
	if len(got) != 1 {
		t.Fatalf("got %d ports, want 1: %+v", len(got), got)
	}
	if got[0].Port != 8080 || got[0].Bind != "127.0.0.1" || got[0].inode != "12345" {
		t.Fatalf("got %+v, want 127.0.0.1:8080 inode 12345", got[0])
	}
}

func TestParseProcNetTCPIPv6(t *testing.T) {
	// ::1 and :: are stored as little-endian 32-bit words.
	data := "  sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode\n" +
		procTCPLine("00000000000000000000000001000000:1F90", "0A", "11") + "\n" +
		procTCPLine("00000000000000000000000000000000:1F91", "0A", "12") + "\n"

	got := parseProcNetTCP([]byte(data), true)
	if len(got) != 2 {
		t.Fatalf("got %d ports, want 2: %+v", len(got), got)
	}
	if got[0].Bind != "::1" || got[0].Port != 8080 {
		t.Fatalf("first = %+v, want [::1]:8080", got[0])
	}
	if got[1].Bind != "::" || got[1].Port != 8081 {
		t.Fatalf("second = %+v, want [::]:8081", got[1])
	}
}

func TestParseProcNetTCPDedupesDualStackByPort(t *testing.T) {
	data := "  sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode\n" +
		procTCPLine("00000000:1F90", "0A", "1") + "\n" +
		procTCPLine("0100007F:1F90", "0A", "2") + "\n"

	got := parseProcNetTCP([]byte(data), false)
	if len(got) != 1 {
		t.Fatalf("got %d ports, want 1 deduped: %+v", len(got), got)
	}
	if got[0].Bind != "127.0.0.1" {
		t.Fatalf("bind = %q, want the specific bind to win", got[0].Bind)
	}
}

func TestMergeListeningPortsExcludesAndDedupes(t *testing.T) {
	in := []ListeningPort{
		{Port: 8080, Bind: "0.0.0.0"},
		{Port: 8080, Bind: "127.0.0.1"},
		{Port: 9090, Bind: "::"},
		{Port: 7070, Bind: "127.0.0.1"},
	}
	got := mergeListeningPorts(in, 7070)
	want := []ListeningPort{
		{Port: 8080, Bind: "127.0.0.1"},
		{Port: 9090, Bind: "::"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestPortWatcherEmitsOnlyOnChangeAndPausesWhenIdle(t *testing.T) {
	var emitted [][]ListeningPort
	calls := 0
	active := true
	current := []ListeningPort{{Port: 3000, Bind: "127.0.0.1", Process: "node"}}
	w := &PortWatcher{
		enabled: func() bool { return true },
		active:  func() bool { return active },
		list: func(int) ([]ListeningPort, error) {
			calls++
			return append([]ListeningPort(nil), current...), nil
		},
		exclude: func() int { return 0 },
		emit:    func(ports []ListeningPort) { emitted = append(emitted, ports) },
	}

	w.poll()
	if len(emitted) != 1 || calls != 1 {
		t.Fatalf("first poll: emitted=%d calls=%d, want 1/1", len(emitted), calls)
	}
	w.poll()
	if len(emitted) != 1 || calls != 2 {
		t.Fatalf("unchanged poll: emitted=%d calls=%d, want 1/2", len(emitted), calls)
	}

	current = []ListeningPort{{Port: 8080, Bind: "127.0.0.1"}, {Port: 3000, Bind: "127.0.0.1", Process: "node"}}
	w.poll()
	if len(emitted) != 2 {
		t.Fatalf("changed poll: emitted=%d, want 2", len(emitted))
	}
	if emitted[1][0].Port != 3000 || emitted[1][1].Port != 8080 {
		t.Fatalf("emitted ports not sorted: %+v", emitted[1])
	}

	active = false
	w.poll()
	if calls != 3 {
		t.Fatalf("idle poll scanned ports (calls=%d), want no scan", calls)
	}
	if len(emitted) != 2 {
		t.Fatalf("idle poll emitted, want silence")
	}
}

func TestPortWatcherDoesNotEmitEmptyInitialList(t *testing.T) {
	emitted := 0
	w := &PortWatcher{
		enabled: func() bool { return true },
		active:  func() bool { return true },
		list:    func(int) ([]ListeningPort, error) { return nil, nil },
		exclude: func() int { return 0 },
		emit:    func([]ListeningPort) { emitted++ },
	}
	w.poll()
	if emitted != 0 {
		t.Fatalf("emitted %d times for an initial empty list, want 0", emitted)
	}
}

// TestIsInternalMCPDaemonCmdline: the internal Fabrik MCP daemon listens on a private socket, so its port must
// never be offered as forwardable. /proc/<pid>/cmdline is NUL-separated argv.
func TestIsInternalMCPDaemonCmdline(t *testing.T) {
	cases := []struct {
		name    string
		cmdline string
		want    bool
	}{
		{"daemon", "/usr/local/bin/fabrik\x00mcp\x00serve\x00", true},
		{"daemon with flags", "/usr/local/bin/fabrik\x00mcp\x00serve\x00--addr\x00127.0.0.1:0\x00", true},
		{"windows style binary", `C:\Program Files\fabrik\fabrik.exe` + "\x00mcp\x00serve\x00", true},
		{"mcp stdio client", "/usr/local/bin/fabrik\x00mcp\x00stdio\x00", false},
		{"mcp root", "/usr/local/bin/fabrik\x00mcp\x00", false},
		{"other binary", "/usr/bin/node\x00mcp\x00serve\x00", false},
		{"fabrik named helper", "/usr/local/bin/fabrik-helper\x00mcp\x00serve\x00", false},
		{"empty", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := isInternalMCPDaemonCmdline([]byte(tc.cmdline)); got != tc.want {
				t.Fatalf("isInternalMCPDaemonCmdline(%q) = %v, want %v", tc.cmdline, got, tc.want)
			}
		})
	}
}
