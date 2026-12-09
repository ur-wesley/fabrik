//go:build !linux

package remoteserver

import "testing"

// TestParseNetstatListeningLocale covers the localized state column: netstat translates the socket state, so a
// German Windows prints ABHÖREN where an English one prints LISTENING. Comparing the state name finds no port
// on a non-English host, so the parser recognises a listening row by its wildcard foreign address instead.
func TestParseNetstatListeningLocale(t *testing.T) {
	const header = "\nActive Connections\n\n  Proto  Local Address          Foreign Address        State           PID\n"
	cases := []struct {
		name string
		out  string
		want []ListeningPort
	}{
		{
			name: "english",
			out: header +
				"  TCP    0.0.0.0:135            0.0.0.0:0              LISTENING       1000\n" +
				"  TCP    127.0.0.1:3000         0.0.0.0:0              LISTENING       5000\n",
			want: []ListeningPort{
				{Port: 135, Bind: "0.0.0.0", PID: 1000},
				{Port: 3000, Bind: "127.0.0.1", PID: 5000},
			},
		},
		{
			name: "german",
			out: "\nAktive Verbindungen\n\n  Proto  Lokale Adresse         Remoteadresse          Status          PID\n" +
				"  TCP    0.0.0.0:135            0.0.0.0:0              ABHÖREN         1000\n" +
				"  TCP    127.0.0.1:3000         0.0.0.0:0              ABHÖREN         5000\n",
			want: []ListeningPort{
				{Port: 135, Bind: "0.0.0.0", PID: 1000},
				{Port: 3000, Bind: "127.0.0.1", PID: 5000},
			},
		},
		{
			name: "tcpv6 loopback",
			out: header +
				"  TCP    [::]:135               [::]:0                 LISTENING       1000\n" +
				"  TCP    [::1]:5173             [::]:0                 ABHÖREN         6000\n",
			want: []ListeningPort{
				{Port: 135, Bind: "::", PID: 1000},
				{Port: 5173, Bind: "::1", PID: 6000},
			},
		},
		{
			name: "connected sockets are not listeners",
			out: header +
				"  TCP    127.0.0.1:50000        127.0.0.1:3000         ESTABLISHED     4000\n" +
				"  TCP    127.0.0.1:3001         127.0.0.1:50000        TIME_WAIT       0\n" +
				"  TCP    127.0.0.1:3002         127.0.0.1:50000        SCHLIESSEN_WARTEN 4000\n" +
				"  TCP    127.0.0.1:3003         0.0.0.0:0              ABHÖREN         7000\n",
			want: []ListeningPort{
				{Port: 3003, Bind: "127.0.0.1", PID: 7000},
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := parseNetstatListening(tc.out)
			if len(got) != len(tc.want) {
				t.Fatalf("got %d ports, want %d: %+v", len(got), len(tc.want), got)
			}
			for i, want := range tc.want {
				if got[i].Port != want.Port || got[i].Bind != want.Bind || got[i].PID != want.PID {
					t.Fatalf("port %d = %+v, want %+v", i, got[i], want)
				}
			}
		})
	}
}

// TestParseNetstatListeningTCPUDPGuard: only TCP rows are kept, so a UDP row with the same placeholder peer never
// shows up as forwardable.
func TestParseNetstatListeningSkipsUDP(t *testing.T) {
	out := "\nAktive Verbindungen\n\n" +
		"  UDP    0.0.0.0:5353           *:*                                    900\n" +
		"  TCP    0.0.0.0:8080           0.0.0.0:0              ABHÖREN         8000\n"
	got := parseNetstatListening(out)
	if len(got) != 1 || got[0].Port != 8080 {
		t.Fatalf("got %+v, want only the TCP listener on 8080", got)
	}
}
