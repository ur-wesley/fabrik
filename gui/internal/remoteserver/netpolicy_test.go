package remoteserver

import (
	"context"
	"net"
	"testing"
)

func TestAllowedIP(t *testing.T) {
	cases := []struct {
		ip   string
		want bool
	}{
		{"127.0.0.1", true},
		{"::1", true},
		{"100.64.0.1", true},
		{"100.127.255.254", true},
		{"fd7a:115c:a1e0::1", true},
		{"10.1.2.3", true},
		{"172.16.0.1", true},
		{"172.31.255.255", true},
		{"192.168.1.10", true},
		{"fd00::1", true},
		{"0.0.0.0", false},
		{"::", false},
		{"8.8.8.8", false},
		{"100.128.0.1", false},
		{"172.32.0.1", false},
		{"169.254.1.1", false},
		{"2001:db8::1", false},
		{"::ffff:8.8.8.8", false},
		{"::ffff:10.0.0.1", true},
		{"::ffff:100.64.0.1", true},
	}
	for _, c := range cases {
		t.Run(c.ip, func(t *testing.T) {
			ip := net.ParseIP(c.ip)
			if ip == nil {
				t.Fatalf("bad test ip %q", c.ip)
			}
			if got := AllowedIP(ip); got != c.want {
				t.Fatalf("AllowedIP(%s) = %v, want %v", c.ip, got, c.want)
			}
		})
	}
	if AllowedIP(nil) {
		t.Fatal("AllowedIP(nil) = true, want false")
	}
}

func TestValidateBindAddr(t *testing.T) {
	ok := []string{"100.101.102.103:7420", "127.0.0.1:7420", "[::1]:7420", "192.168.1.5:65535"}
	for _, addr := range ok {
		if err := ValidateBindAddr(addr); err != nil {
			t.Errorf("ValidateBindAddr(%q) = %v, want nil", addr, err)
		}
	}
	bad := []string{"0.0.0.0:7420", "[::]:7420", "example.com:7420", "10.0.0.1:0", "10.0.0.1:70000", "8.8.8.8:7420", "10.0.0.1", ":7420"}
	for _, addr := range bad {
		if err := ValidateBindAddr(addr); err == nil {
			t.Errorf("ValidateBindAddr(%q) = nil, want error", addr)
		}
	}
	err := ValidateBindAddr("example.com:7420")
	if err == nil || err.Error() != "bind address must be an IP on loopback, Tailscale or a private LAN" {
		t.Fatalf("hostname error = %v", err)
	}
}

func TestAllowedPeer(t *testing.T) {
	if AllowedPeer("8.8.8.8:5000") {
		t.Error("public peer allowed")
	}
	if !AllowedPeer("[::1]:5000") {
		t.Error("loopback peer refused")
	}
	if !AllowedPeer("100.100.1.2:5000") {
		t.Error("tailscale peer refused")
	}
	for _, garbage := range []string{"", "garbage", "10.0.0.1", "example.com:5000", ":::"} {
		if AllowedPeer(garbage) {
			t.Errorf("AllowedPeer(%q) = true, want false", garbage)
		}
	}
}

func TestParseTailscaleIP(t *testing.T) {
	good := map[string]string{
		"100.101.102.103\n":  "100.101.102.103",
		"  100.64.0.1  \r\n": "100.64.0.1",
		"\n100.100.1.1\n":    "100.100.1.1",
		"100.127.255.254\n":  "100.127.255.254",
	}
	for out, want := range good {
		got, err := parseTailscaleIP([]byte(out))
		if err != nil || got != want {
			t.Errorf("parseTailscaleIP(%q) = %q, %v; want %q", out, got, err, want)
		}
	}
	bad := []string{"", "\n", "192.168.1.5\n", "100.128.0.1\n", "fd7a:115c:a1e0::1\n", "not-an-ip\n"}
	for _, out := range bad {
		if got, err := parseTailscaleIP([]byte(out)); err == nil {
			t.Errorf("parseTailscaleIP(%q) = %q, nil; want error", out, got)
		}
	}
	if got, err := parseTailscaleIP([]byte("::ffff:100.64.1.1\n")); err == nil {
		t.Errorf("parseTailscaleIP accepted IPv4-mapped IPv6 %q", got)
	}
}

func TestDetectTailscaleIPUsesInjectedRunner(t *testing.T) {
	orig := runTailscaleIP
	t.Cleanup(func() { runTailscaleIP = orig })

	runTailscaleIP = func(ctx context.Context) ([]byte, error) {
		if _, ok := ctx.Deadline(); !ok {
			t.Error("runner context has no deadline")
		}
		return []byte("100.90.80.70\n"), nil
	}
	ip, err := DetectTailscaleIP(context.Background())
	if err != nil || ip != "100.90.80.70" {
		t.Fatalf("DetectTailscaleIP = %q, %v", ip, err)
	}

	runTailscaleIP = func(ctx context.Context) ([]byte, error) {
		return []byte("8.8.8.8\n"), nil
	}
	if _, err := DetectTailscaleIP(context.Background()); err == nil {
		t.Fatal("DetectTailscaleIP accepted a non-Tailscale address")
	}

	runTailscaleIP = func(ctx context.Context) ([]byte, error) {
		return nil, context.DeadlineExceeded
	}
	if _, err := DetectTailscaleIP(context.Background()); err == nil {
		t.Fatal("DetectTailscaleIP swallowed runner error")
	}
}

func TestValidateListenAddrBareIPAndPort(t *testing.T) {
	for _, ok := range []string{"10.0.0.5", "127.0.0.1:7420", "[fd7a::1]", "[fd7a::1]:7420"} {
		if err := ValidateListenAddr(ok); err != nil {
			t.Fatalf("ValidateListenAddr(%q): %v", ok, err)
		}
	}
	for _, bad := range []string{"0.0.0.0", "8.8.8.8", "example.com", "10.0.0.1:0", "10.0.0.1:70000", ""} {
		if err := ValidateListenAddr(bad); err == nil {
			t.Fatalf("ValidateListenAddr(%q) should fail", bad)
		}
	}
}
