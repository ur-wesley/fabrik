package terminal

import (
	"bytes"
	"errors"
	"os/exec"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/aymanbagabas/go-pty"
	"github.com/ur-wesley/fabrik/gui/internal/events"
)

type session struct {
	pty          pty.Pty
	done         chan struct{}
	readyCh      chan struct{}
	cmd          *pty.Cmd
	ring         *ringBuffer
	procCommand  string
	workDir      string
	lastInputCmd string
	inputLineBuf strings.Builder
	oscCarry     []byte
	info         SessionInfo
	// outMu guards the replay ring together with seq, so a snapshot's Seq names exactly the last
	// chunk its Data contains.
	outMu       sync.Mutex
	seq         int64
	closeOnce   sync.Once
	readyOnce   sync.Once
	mu          sync.Mutex
	procRunning bool
	oscRunning  bool
}

func (ts *session) markReady() {
	if ts.readyCh != nil {
		ts.readyOnce.Do(func() { close(ts.readyCh) })
	}
}

func (ts *session) snapshot() SessionInfo {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	return ts.snapshotLocked()
}

func (ts *session) snapshotLocked() SessionInfo {
	cp := ts.info
	if ts.info.ExitCode != nil {
		code := *ts.info.ExitCode
		cp.ExitCode = &code
	}
	return cp
}

// recordOutput appends output to the replay ring and returns its sequence number. The ring write
// and the sequence assignment happen under one lock.
func (ts *session) recordOutput(raw []byte) int64 {
	ts.outMu.Lock()
	defer ts.outMu.Unlock()
	ts.ring.Write(raw)
	ts.seq++
	return ts.seq
}

// bufferSnapshot returns the replay buffer and the sequence number of the last chunk in it.
func (ts *session) bufferSnapshot() BufferSnapshot {
	ts.outMu.Lock()
	defer ts.outMu.Unlock()
	return BufferSnapshot{Data: ts.ring.String(), Seq: ts.seq}
}

func (ts *session) close() {
	ts.closeOnce.Do(func() {
		close(ts.done)
		ts.mu.Lock()
		ptmx := ts.pty
		cmd := ts.cmd
		pid := ts.info.PID
		ts.mu.Unlock()
		if ptmx != nil {
			if err := ptmx.Close(); err != nil {
				// Best-effort cleanup; nothing to report.
				_ = err
			}
		}
		if pid > 0 {
			terminateTerminalPIDTree(pid)
		}
		if cmd != nil && cmd.Process != nil {
			if err := cmd.Process.Kill(); err != nil {
				// Process may have already exited; nothing to report.
				_ = err
			}
		}
	})
}

func captureSubmittedInputLine(sess *session, data string) {
	if strings.ContainsAny(data, "\x03\x04\x1b") {
		sess.inputLineBuf.Reset()
		return
	}
	for _, r := range data {
		switch r {
		case '\r', '\n':
			line := strings.TrimSpace(sess.inputLineBuf.String())
			sess.inputLineBuf.Reset()
			if line != "" {
				fields := strings.Fields(line)
				if len(fields) > 0 {
					sess.lastInputCmd = fields[0]
				}
			}
		case '\x7f', '\b':
			cur := sess.inputLineBuf.String()
			if len(cur) > 0 {
				_, size := utf8.DecodeLastRuneInString(cur)
				sess.inputLineBuf.Reset()
				sess.inputLineBuf.WriteString(cur[:len(cur)-size])
			}
		default:
			if r >= 32 && sess.inputLineBuf.Len() < 256 {
				sess.inputLineBuf.WriteRune(r)
			}
		}
	}
}

func pumpOutput(sess *session, emit events.Emitter) {
	chunkCh := make(chan []byte, 64)
	go func() {
		defer close(chunkCh)
		buf := make([]byte, 8192)
		for {
			n, err := sess.pty.Read(buf)
			if n > 0 {
				sess.markReady()
				cp := make([]byte, n)
				copy(cp, buf[:n])
				select {
				case chunkCh <- cp:
				case <-sess.done:
					return
				}
			}
			if err != nil {
				return
			}
		}
	}()

	ticker := time.NewTicker(flushInterval)
	defer ticker.Stop()

	var pending bytes.Buffer
	flush := func() {
		if pending.Len() == 0 {
			return
		}
		raw := pending.Bytes()
		// Cap any single UI event payload to maxBatchBytes while keeping the replay ring complete
		// up to ringBufferBytes. The frontend can resync from BufferSnapshot if needed.
		emitRaw := raw
		if len(emitRaw) > maxBatchBytes {
			emitRaw = emitRaw[len(emitRaw)-maxBatchBytes:]
		}
		payload := string(emitRaw)

		seq := sess.recordOutput(raw)
		stateChanged := applyOSCSequences(sess, raw)
		if pending.Cap() > ringBufferBytes {
			pending = bytes.Buffer{}
		} else {
			pending.Reset()
		}
		snap := sess.snapshot()
		emit.Emit(EventOutput, OutputEvent{
			SessionID: snap.ID,
			RepoPath:  snap.RepoPath,
			Data:      payload,
			Seq:       seq,
		})
		if stateChanged {
			emit.Emit(EventState, StateEvent{Session: snap})
		}
	}

	for {
		select {
		case chunk, ok := <-chunkCh:
			if !ok {
				flush()
				return
			}
			pending.Write(chunk)
			// Bound pending during bursts so a slow ticker or flooded PTY never grows pending past ringBufferBytes.
			if pending.Len() > ringBufferBytes*2 {
				tail := append([]byte(nil), pending.Bytes()[pending.Len()-ringBufferBytes:]...)
				pending = bytes.Buffer{}
				pending.Write(tail)
			}
		case <-ticker.C:
			flush()
		case <-sess.done:
			flush()
			return
		}
	}
}

func monitorProcess(sess *session, emit events.Emitter, detect func(pid int) (bool, string)) {
	waitCh := make(chan error, 1)
	go func() {
		waitCh <- sess.cmd.Wait()
	}()

	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()

	for {
		select {
		case err := <-waitCh:
			exitCode := 0
			if err != nil {
				var exitErr *exec.ExitError
				if errors.As(err, &exitErr) {
					exitCode = exitErr.ExitCode()
				} else if sess.cmd.ProcessState != nil {
					exitCode = sess.cmd.ProcessState.ExitCode()
				} else {
					exitCode = 1
				}
			} else if sess.cmd.ProcessState != nil {
				exitCode = sess.cmd.ProcessState.ExitCode()
			}
			sess.mu.Lock()
			sess.info.Status = "exited"
			sess.info.RunningTask = false
			sess.info.ActiveCommand = ""
			sess.info.TaskStartedAt = ""
			sess.info.ExitCode = &exitCode
			snap := sess.snapshotLocked()
			sess.mu.Unlock()
			emit.Emit(EventState, StateEvent{Session: snap})
			sess.close()
			return

		case <-ticker.C:
			sess.mu.Lock()
			pid := sess.info.PID
			status := sess.info.Status
			sess.mu.Unlock()
			if status != "running" || pid <= 0 {
				continue
			}
			procRunning, procCmd := detect(pid)
			sess.mu.Lock()
			sess.procRunning = procRunning
			sess.procCommand = procCmd
			changed := reconcileTaskStateLocked(sess)
			var snap SessionInfo
			if changed {
				snap = sess.snapshotLocked()
			}
			sess.mu.Unlock()
			if changed {
				emit.Emit(EventState, StateEvent{Session: snap})
			}

		case <-sess.done:
			return
		}
	}
}
