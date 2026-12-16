package remoteserver

import "testing"

func TestCompatibleVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"2.1.0", "2.1.5", true},
		{"2.1.0", "2.2.0", false},
		{"2.1.0", "3.1.0", false},
		{"2.1", "2.1.0", true},
		{"dev", "dev", true},
		{"dev", "2.1.0", false},
		{"2.1.0", "dev", false},
		{"2.1.0", "", false},
		{"", "", false},
		{"2", "2", false},
	}
	for _, c := range cases {
		if got := CompatibleVersions(c.a, c.b); got != c.want {
			t.Errorf("CompatibleVersions(%q, %q) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}

func TestHelloAcceptable(t *testing.T) {
	cases := []struct {
		name          string
		hello         Hello
		serverVersion string
		want          bool
	}{
		// Desktop clients keep the exact CompatibleVersions rule.
		{"desktop empty kind same version", Hello{Protocol: 1, AppVersion: "2.1.4"}, "2.1.0", true},
		{"desktop kind same version", Hello{Protocol: 1, AppVersion: "2.1.4", ClientKind: ClientKindDesktop}, "2.1.0", true},
		{"desktop empty kind minor mismatch", Hello{Protocol: 1, AppVersion: "2.2.0"}, "2.1.0", false},
		{"desktop kind minor mismatch", Hello{Protocol: 1, AppVersion: "2.2.0", ClientKind: ClientKindDesktop}, "2.1.0", false},
		{"desktop kind dev mismatch", Hello{Protocol: 1, AppVersion: "2.1.0", ClientKind: ClientKindDesktop}, "dev", false},
		{"desktop empty kind dev mismatch", Hello{Protocol: 1, AppVersion: "dev"}, "2.1.0", false},
		{"desktop empty version rejected", Hello{Protocol: 1, AppVersion: ""}, "2.1.0", false},
		{"unknown kind stays strict", Hello{Protocol: 1, AppVersion: "2.2.0", ClientKind: "tablet"}, "2.1.0", false},

		// Mobile protocol 1 accepts across minor and dev differences when app_version is present.
		{"mobile minor mismatch accepted", Hello{Protocol: 1, AppVersion: "1.4.0", ClientKind: ClientKindMobile}, "2.1.0", true},
		{"mobile major mismatch accepted", Hello{Protocol: 1, AppVersion: "9.8.7", ClientKind: ClientKindMobile}, "2.1.0", true},
		{"mobile dev app against release server", Hello{Protocol: 1, AppVersion: "dev", ClientKind: ClientKindMobile}, "2.1.0", true},
		{"mobile release app against dev server", Hello{Protocol: 1, AppVersion: "1.4.0", ClientKind: ClientKindMobile}, "dev", true},
		{"mobile matching version accepted", Hello{Protocol: 1, AppVersion: "2.1.0", ClientKind: ClientKindMobile}, "2.1.0", true},

		// Mobile still rejected on protocol mismatch or missing app_version.
		{"mobile protocol 2 rejected", Hello{Protocol: 2, AppVersion: "1.4.0", ClientKind: ClientKindMobile}, "2.1.0", false},
		{"mobile protocol 0 rejected", Hello{Protocol: 0, AppVersion: "1.4.0", ClientKind: ClientKindMobile}, "2.1.0", false},
		{"mobile empty app version rejected", Hello{Protocol: 1, AppVersion: "", ClientKind: ClientKindMobile}, "2.1.0", false},
		{"mobile blank app version rejected", Hello{Protocol: 1, AppVersion: "   ", ClientKind: ClientKindMobile}, "2.1.0", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := HelloAcceptable(c.hello, c.serverVersion); got != c.want {
				t.Errorf("HelloAcceptable(%+v, %q) = %v, want %v", c.hello, c.serverVersion, got, c.want)
			}
		})
	}
}
