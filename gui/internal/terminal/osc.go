package terminal

import (
	"bytes"
	"strconv"
	"strings"
	"time"
)

func reconcileTaskStateLocked(sess *session) bool {
	prevRunning := sess.info.RunningTask
	prevCmd := sess.info.ActiveCommand

	nextRunning := sess.procRunning || sess.oscRunning
	nextCmd := ""
	if nextRunning {
		if sess.procCommand != "" {
			nextCmd = sess.procCommand
		} else if sess.lastInputCmd != "" {
			nextCmd = sess.lastInputCmd
		} else {
			nextCmd = "running"
		}
	}

	if nextRunning && !prevRunning {
		sess.info.TaskStartedAt = time.Now().UTC().Format(time.RFC3339Nano)
	} else if !nextRunning && prevRunning {
		sess.info.TaskStartedAt = ""
		sess.lastInputCmd = ""
	}

	sess.info.RunningTask = nextRunning
	sess.info.ActiveCommand = nextCmd
	return prevRunning != nextRunning || prevCmd != nextCmd
}

// applyOSCSequences inspects ESC ] ... BEL/ST sequences for window titles (OSC 0/2)
// and FinalTerm/Ghostty shell integration (OSC 133).
func applyOSCSequences(sess *session, chunk []byte) bool {
	if len(chunk) == 0 {
		return false
	}
	sess.mu.Lock()
	defer sess.mu.Unlock()

	buf := append(sess.oscCarry, chunk...)
	sess.oscCarry = nil
	changed := false

	i := 0
	for i < len(buf) {
		escIdx := bytes.Index(buf[i:], []byte{0x1b, ']'})
		if escIdx < 0 {
			break
		}
		start := i + escIdx + 2
		end, termLen := findOSCTerminator(buf[start:])
		if end < 0 {
			tail := buf[i+escIdx:]
			if len(tail) <= 2048 {
				sess.oscCarry = append([]byte(nil), tail...)
			}
			break
		}
		seq := string(buf[start : start+end])
		if handleOSCBodyLocked(sess, seq) {
			changed = true
		}
		i = start + end + termLen
	}
	return changed
}

func findOSCTerminator(data []byte) (end int, termLen int) {
	for idx := 0; idx < len(data); idx++ {
		if data[idx] == 0x07 {
			return idx, 1
		}
		if data[idx] == 0x1b && idx+1 < len(data) && data[idx+1] == '\\' {
			return idx, 2
		}
	}
	return -1, 0
}

func handleOSCBodyLocked(sess *session, body string) bool {
	if strings.HasPrefix(body, "0;") || strings.HasPrefix(body, "2;") {
		title := strings.TrimSpace(body[2:])
		if title != "" && len(title) <= 120 && title != sess.info.Title {
			sess.info.Title = title
			return true
		}
		return false
	}
	if strings.HasPrefix(body, "133;") {
		parts := strings.Split(body[4:], ";")
		if len(parts) == 0 {
			return false
		}
		switch parts[0] {
		case "C":
			sess.oscRunning = true
			return reconcileTaskStateLocked(sess)
		case "D":
			sess.oscRunning = false
			if len(parts) > 1 {
				if code, err := strconv.Atoi(strings.TrimSpace(parts[1])); err == nil {
					sess.info.ExitCode = &code
				}
			}
			return reconcileTaskStateLocked(sess)
		case "A":
			sess.oscRunning = false
			return reconcileTaskStateLocked(sess)
		}
	}
	return false
}
