//go:build t3live

package t3engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestLiveT3CodeEngine boots the locally installed t3 binary against a temp
// base dir, issues an auth session, exercises the real WebSocket Effect RPC
// surface and shuts the process tree down cleanly.
func TestLiveT3CodeEngine(t *testing.T) {
	baseDir := t.TempDir()
	sup := New(Config{BaseDir: baseDir})
	t.Cleanup(func() { _ = sup.Stop() })

	initial := sup.Status()
	if initial.State == StateNotInstalled {
		t.Fatalf("local t3 binary not found: %s", initial.LastError)
	}
	t.Logf("using t3 binary %s", initial.BinaryPath)

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	ep, err := sup.EnsureRunning(ctx)
	if err != nil {
		t.Fatalf("EnsureRunning: %v", err)
	}
	st := sup.Status()
	if st.State != StateRunning {
		t.Fatalf("State = %q, want running (lastError=%q)", st.State, st.LastError)
	}
	if ep.Origin == "" || st.Origin != ep.Origin {
		t.Fatalf("origin mismatch: endpoint=%q status=%q", ep.Origin, st.Origin)
	}
	wantWS := fmt.Sprintf("ws://127.0.0.1:%d/ws?orchestrationProtocol=2", st.Port)
	if ep.WSURL != wantWS {
		t.Fatalf("WSURL = %q, want %q", ep.WSURL, wantWS)
	}
	if ep.Token == "" {
		t.Fatal("endpoint token is empty")
	}
	if ep.EnvironmentID == "" || ep.ServerVersion == "" {
		t.Fatalf("incomplete endpoint: %+v", ep)
	}
	if ep.ProtocolVersion != OrchestrationProtocolVersion {
		t.Fatalf("ProtocolVersion = %d, want %d", ep.ProtocolVersion, OrchestrationProtocolVersion)
	}
	if st.Version != ep.ServerVersion {
		t.Fatalf("status version %q != endpoint server version %q", st.Version, ep.ServerVersion)
	}
	t.Logf("t3 server %s ready at %s (environment %s)", ep.ServerVersion, ep.Origin, ep.EnvironmentID)

	probeCtx, probeCancel := context.WithTimeout(ctx, 5*time.Second)
	defer probeCancel()
	info, err := probeEnvironment(probeCtx, ep.Origin)
	if err != nil {
		t.Fatalf("probe readiness endpoint: %v", err)
	}
	if info.EnvironmentID != ep.EnvironmentID || info.OrchestrationProtocolVersion != OrchestrationProtocolVersion {
		t.Fatalf("readiness mismatch: %+v vs endpoint %+v", info, ep)
	}

	client := NewRPCClient()
	t.Cleanup(func() { _ = client.Close() })
	connectCtx, connectCancel := context.WithTimeout(ctx, 15*time.Second)
	defer connectCancel()
	if err := client.Connect(connectCtx, ep.WSURL, ep.Token); err != nil {
		t.Fatalf("RPC Connect: %v", err)
	}
	if !client.IsConnected() {
		t.Fatal("RPC client should be connected")
	}

	var probe struct {
		ServerTime string `json:"serverTime"`
	}
	callCtx, callCancel := context.WithTimeout(ctx, 15*time.Second)
	defer callCancel()
	if err := client.Call(callCtx, MethodServerProbe, map[string]any{}, &probe); err != nil {
		t.Fatalf("server.probe: %v", err)
	}
	if strings.TrimSpace(probe.ServerTime) == "" {
		t.Fatalf("server.probe returned empty serverTime: %+v", probe)
	}
	t.Logf("server.probe serverTime=%s", probe.ServerTime)

	var config struct {
		Environment struct {
			EnvironmentID                string `json:"environmentId"`
			ServerVersion                string `json:"serverVersion"`
			OrchestrationProtocolVersion int    `json:"orchestrationProtocolVersion"`
		} `json:"environment"`
	}
	if err := client.Call(callCtx, MethodServerGetConfig, map[string]any{}, &config); err != nil {
		t.Fatalf("server.getConfig: %v", err)
	}
	if config.Environment.EnvironmentID != ep.EnvironmentID {
		t.Fatalf("config environmentId = %q, want %q", config.Environment.EnvironmentID, ep.EnvironmentID)
	}
	if config.Environment.ServerVersion != ep.ServerVersion {
		t.Fatalf("config serverVersion = %q, want %q", config.Environment.ServerVersion, ep.ServerVersion)
	}
	if config.Environment.OrchestrationProtocolVersion != OrchestrationProtocolVersion {
		t.Fatalf("config protocol = %d, want %d", config.Environment.OrchestrationProtocolVersion, OrchestrationProtocolVersion)
	}

	var scratch struct {
		ProjectID string `json:"projectId"`
	}
	if err := client.Call(callCtx, MethodProjectsEnsureScratch, map[string]any{}, &scratch); err != nil {
		t.Fatalf("projects.ensureScratch: %v", err)
	}
	if strings.TrimSpace(scratch.ProjectID) == "" {
		t.Fatalf("projects.ensureScratch returned empty projectId: %+v", scratch)
	}
	t.Logf("projects.ensureScratch projectId=%s", scratch.ProjectID)

	subCtx, subCancel := context.WithTimeout(ctx, 20*time.Second)
	defer subCancel()
	snapshotCh := make(chan json.RawMessage, 1)
	subErrCh := make(chan error, 1)
	go func() {
		subErrCh <- client.Subscribe(subCtx, MethodOrchestrationSubscribeShell, map[string]any{}, func(raw json.RawMessage) error {
			select {
			case snapshotCh <- append(json.RawMessage(nil), raw...):
			default:
			}
			subCancel()
			return nil
		})
	}()

	var firstItem json.RawMessage
	select {
	case firstItem = <-snapshotCh:
	case <-time.After(15 * time.Second):
		t.Fatal("timed out waiting for orchestration.subscribeShell snapshot")
	}
	var item struct {
		Kind     string          `json:"kind"`
		Snapshot json.RawMessage `json:"snapshot"`
	}
	if err := json.Unmarshal(firstItem, &item); err != nil {
		t.Fatalf("decode subscribeShell item: %v (raw=%s)", err, string(firstItem))
	}
	if item.Kind != "snapshot" || len(item.Snapshot) == 0 {
		t.Fatalf("subscribeShell first item = %s, want snapshot", string(firstItem))
	}
	select {
	case err := <-subErrCh:
		if err != nil && !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("orchestration.subscribeShell: %v", err)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("Subscribe did not return after cancellation")
	}
	t.Logf("orchestration.subscribeShell snapshot received (%d bytes)", len(item.Snapshot))

	// Cancelling the subscription must only interrupt that stream, not the socket.
	var probeAfter struct {
		ServerTime string `json:"serverTime"`
	}
	if err := client.Call(callCtx, MethodServerProbe, map[string]any{}, &probeAfter); err != nil {
		t.Fatalf("server.probe after subscription cancel: %v", err)
	}
	if probeAfter.ServerTime == "" {
		t.Fatal("server.probe after cancel returned empty serverTime")
	}

	if err := client.Close(); err != nil {
		t.Fatalf("RPC Close: %v", err)
	}
	if client.IsConnected() {
		t.Fatal("RPC client still reports connected after Close")
	}

	port := st.Port
	if err := sup.Stop(); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if got := sup.Status().State; got != StateStopped {
		t.Fatalf("State after Stop = %q, want stopped", got)
	}
	waitFor(t, 10*time.Second, func() bool {
		conn, err := net.DialTimeout("tcp", "127.0.0.1:"+strconv.Itoa(port), 200*time.Millisecond)
		if err != nil {
			return true
		}
		_ = conn.Close()
		return false
	}, "live t3 server port closed after Stop")
}
