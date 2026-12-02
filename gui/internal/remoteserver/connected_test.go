package remoteserver

import (
	"testing"
	"time"
)

// connectedFixture is a bare Server whose clock the test moves by hand.
func connectedFixture(t *testing.T) (*Server, *time.Time) {
	t.Helper()
	now := time.Unix(1_000_000, 0)
	s := &Server{
		conns: make(map[string]map[*conn]struct{}),
		deps:  Deps{Clock: func() time.Time { return now }},
	}
	return s, &now
}

func TestConnectedDevicesOneEntryPerDevice(t *testing.T) {
	s, now := connectedFixture(t)
	t0 := *now
	laptopOld := &conn{s: s, dev: Device{ID: "dev-a", Name: "Laptop"}, ip: "10.0.0.2"}
	laptopNew := &conn{s: s, dev: Device{ID: "dev-a", Name: "Laptop"}, ip: "10.0.0.9"}
	phone := &conn{s: s, dev: Device{ID: "dev-b", Name: "Phone"}, ip: "10.0.0.3"}

	s.register(laptopOld)
	*now = t0.Add(time.Minute)
	s.register(phone)
	*now = t0.Add(5 * time.Minute)
	s.register(laptopNew)

	got := s.ConnectedDevices()
	want := []ConnectedDevice{
		{DeviceID: "dev-a", Name: "Laptop", IP: "10.0.0.9", Since: t0},
		{DeviceID: "dev-b", Name: "Phone", IP: "10.0.0.3", Since: t0.Add(time.Minute)},
	}
	if len(got) != len(want) {
		t.Fatalf("ConnectedDevices = %+v, want %d entries", got, len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("entry %d = %+v, want %+v", i, got[i], want[i])
		}
	}

	// Dropping the older Laptop socket keeps the device; its Since moves to the surviving connection.
	s.unregister(laptopOld)
	got = s.ConnectedDevices()
	if len(got) != 2 || got[0].Since != t0.Add(5*time.Minute) {
		t.Fatalf("after one Laptop socket closes: %+v", got)
	}

	s.unregister(laptopNew)
	got = s.ConnectedDevices()
	if len(got) != 1 || got[0].DeviceID != "dev-b" {
		t.Fatalf("after all Laptop sockets close: %+v, want only Phone", got)
	}
}

func TestConnectedDevicesEmptyIsNotNil(t *testing.T) {
	s, _ := connectedFixture(t)
	if got := s.ConnectedDevices(); got == nil || len(got) != 0 {
		t.Fatalf("ConnectedDevices with no connections = %#v, want empty non-nil slice", got)
	}
}

func TestOnConnectionsChangedFiresOnRegisterAndUnregister(t *testing.T) {
	s, _ := connectedFixture(t)
	calls := 0
	s.OnConnectionsChanged(func() { calls++ })
	c := &conn{s: s, dev: Device{ID: "dev-a", Name: "Laptop"}, ip: "10.0.0.2"}
	s.register(c)
	if calls != 1 {
		t.Fatalf("calls after register = %d, want 1", calls)
	}
	s.unregister(c)
	if calls != 2 {
		t.Fatalf("calls after unregister = %d, want 2", calls)
	}
}

func TestConnectedDevicesOverSockets(t *testing.T) {
	ts := startTestServer(t, nil)
	laptopToken := ts.pair("Laptop", "dev-a")
	phoneToken := ts.pair("Phone", "dev-b")

	laptop1 := ts.connect(laptopToken)
	laptop2 := ts.connect(laptopToken)
	phone := ts.connect(phoneToken)
	waitConnected(t, ts, 2)

	got := ts.srv.ConnectedDevices()
	if got[0].Name != "Laptop" || got[1].Name != "Phone" {
		t.Fatalf("names = %+v, want Laptop then Phone", got)
	}
	if got[0].IP != "127.0.0.1" || got[0].Since.IsZero() {
		t.Fatalf("Laptop entry = %+v, want loopback IP and a Since time", got[0])
	}

	_ = laptop1.CloseNow()
	waitConnected(t, ts, 2)
	_ = laptop2.CloseNow()
	waitConnected(t, ts, 1)
	if got := ts.srv.ConnectedDevices(); got[0].Name != "Phone" {
		t.Fatalf("after Laptop disconnects: %+v, want Phone only", got)
	}
	_ = phone.CloseNow()
	waitConnected(t, ts, 0)
}

// waitConnected polls until ConnectedDevices reports n entries.
func waitConnected(t *testing.T, ts *testServer, n int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		got := ts.srv.ConnectedDevices()
		if len(got) == n {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("ConnectedDevices = %+v, want %d entries", got, n)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
