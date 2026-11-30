package canvasacp

import (
	"context"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/exec"
)

type streamExecRequest struct {
	runner exec.Runner
	ctx    context.Context
	dir    string
	bin    string
	env    []string
	args   []string
}

func parseACPStreamLive(req streamExecRequest, onEvent func(PatchEvent) error) error {
	var dec LineDecoder
	emitted := 0
	emit := func(evs []PatchEvent) error {
		for _, ev := range evs {
			if err := ev.Validate(); err != nil {
				continue
			}
			emitted++
			if err := onEvent(ev); err != nil {
				return err
			}
		}
		return nil
	}
	finish := func(out string) error {
		if err := emit(dec.Flush()); err != nil {
			return err
		}
		if emitted == 0 && strings.TrimSpace(out) != "" {
			return emit(parsePatchEvents(out))
		}
		return nil
	}
	onChunk := func(chunk string) error {
		if err := emit(dec.Push(chunk)); err != nil {
			return err
		}
		if err := req.ctx.Err(); err != nil {
			return err
		}
		return nil
	}
	if len(req.env) > 0 {
		if sr, ok := req.runner.(exec.EnvStreamer); ok {
			out, err := sr.RunStreamEnv(req.ctx, req.dir, req.env, req.bin, onChunk, req.args...)
			if err != nil {
				return err
			}
			return finish(out)
		}
	}
	if sr, ok := req.runner.(exec.Streamer); ok {
		out, err := sr.RunStream(req.ctx, req.dir, req.bin, onChunk, req.args...)
		if err != nil {
			return err
		}
		return finish(out)
	}
	var (
		out string
		err error
	)
	if req.dir != "" {
		out, err = req.runner.RunIn(req.ctx, req.dir, req.bin, req.args...)
	} else {
		out, err = req.runner.Run(req.ctx, req.bin, req.args...)
	}
	if err != nil {
		return err
	}
	return emit(parsePatchEvents(out))
}

func parseACPStdout(req streamExecRequest) ([]PatchEvent, error) {
	var events []PatchEvent
	err := parseACPStreamLive(req, func(ev PatchEvent) error {
		events = append(events, ev)
		return req.ctx.Err()
	})
	if err != nil {
		return nil, err
	}
	return events, nil
}
