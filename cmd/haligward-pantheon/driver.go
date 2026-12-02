package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/relux-works/haligward-pantheon/pkg/agentic/systems/claude"
	claudedriver "github.com/relux-works/haligward-pantheon/pkg/agentic/systems/claude/sessiondriver"
	"github.com/relux-works/haligward-pantheon/pkg/agentic/systems/codex"
	codexdriver "github.com/relux-works/haligward-pantheon/pkg/agentic/systems/codex/sessiondriver"
	"github.com/relux-works/haligward-pantheon/pkg/harnessapi"
	"github.com/relux-works/haligward-pantheon/pkg/harnessregistry"
	"github.com/relux-works/haligward-pantheon/pkg/sessiondriver"
)

type driverCommand struct {
	Op    string               `json:"op"`
	Input *sessiondriver.Input `json:"input,omitempty"`
	Chunk *sessiondriver.Chunk `json:"chunk,omitempty"`
}

func cmdDriver(args []string, stdin io.Reader, stdout io.Writer) int {
	fs := flag.NewFlagSet("driver", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	driverName := fs.String("driver", "", "session driver name")
	noticeMode := fs.String("notice-mode", "", "optional notice mode: synthetic|work-reference")
	permPolicy := fs.String("permission-policy", "", "optional permission policy: yolo")
	cfgJSON := fs.String("config", "{}", "JSON sessiondriver.Config")
	checkpointJSON := fs.String("checkpoint", "", "optional saved JSON checkpoint")
	if err := fs.Parse(args); err != nil || fs.NArg() > 0 {
		return writeError(stdout, "invalid_flags", "usage: driver --driver <name> [--notice-mode <mode>] [--permission-policy <policy>] [--config <json>] [--checkpoint <json>]", 2)
	}

	var cfg sessiondriver.Config
	if strings.TrimSpace(*cfgJSON) != "" {
		dec := json.NewDecoder(strings.NewReader(*cfgJSON))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&cfg); err != nil {
			return writeError(stdout, "invalid_config", err.Error(), 2)
		}
	}
	var saved []byte
	if strings.TrimSpace(*checkpointJSON) != "" {
		saved = []byte(*checkpointJSON)
	}

	var drv sessiondriver.Driver
	var resumeOffset uint64
	var debugEvents []json.RawMessage

	rawName := strings.ToLower(strings.TrimSpace(*driverName))
	canonID := harnessregistry.CanonicalID(harnessapi.ID(rawName))
	switch {
	case canonID == claude.ClaudeCodeHarnessID || rawName == claudedriver.Descriptor().Name:
		d, off, err := claudedriver.OpenDriver(cfg, saved)
		if err != nil {
			return writeError(stdout, driverErrorCode(err), err.Error(), 1)
		}
		drv = d
		resumeOffset = off
	case canonID == codex.CodexCLIHarnessID || rawName == codexdriver.Descriptor().Name:
		d, off, err := codexdriver.OpenDriverWithOptions(cfg, codexdriver.DriverOptions{
			NoticeMode:       strings.TrimSpace(*noticeMode),
			PermissionPolicy: strings.TrimSpace(*permPolicy),
		}, saved)
		if err != nil {
			return writeError(stdout, driverErrorCode(err), err.Error(), 1)
		}
		d.SetDebugObserver(func(frame []byte) {
			cp := make([]byte, len(frame))
			copy(cp, frame)
			debugEvents = append(debugEvents, json.RawMessage(cp))
		})
		drv = d
		resumeOffset = off
	default:
		return writeError(stdout, "unknown_driver", fmt.Sprintf("unknown session driver %q", *driverName), 1)
	}

	if code := writeJSON(stdout, map[string]any{
		"protocol":      protocolVersion,
		"op":            "ready",
		"descriptor":    drv.Descriptor(),
		"resume_offset": resumeOffset,
	}); code != 0 {
		return code
	}

	scanner := bufio.NewScanner(stdin)
	scanner.Buffer(make([]byte, 0, 16*1024), maxInputBytes)
	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}
		var cmd driverCommand
		dec := json.NewDecoder(bytes.NewReader(line))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&cmd); err != nil {
			_ = writeJSON(stdout, map[string]any{"ok": false, "error": apiError{Code: "invalid_command", Message: err.Error()}})
			continue
		}
		debugEvents = nil
		switch cmd.Op {
		case "descriptor":
			_ = writeJSON(stdout, map[string]any{"ok": true, "descriptor": drv.Descriptor()})
		case "begin":
			tr, err := drv.Begin()
			if err != nil {
				_ = writeJSON(stdout, map[string]any{"ok": false, "error": apiError{Code: driverErrorCode(err), Message: err.Error()}})
				continue
			}
			_ = writeJSON(stdout, map[string]any{"ok": true, "transition": tr})
		case "prepare":
			if cmd.Input == nil {
				_ = writeJSON(stdout, map[string]any{"ok": false, "error": apiError{Code: "invalid_command", Message: "prepare requires input"}})
				continue
			}
			tr, err := drv.Prepare(*cmd.Input)
			if err != nil {
				_ = writeJSON(stdout, map[string]any{"ok": false, "error": apiError{Code: driverErrorCode(err), Message: err.Error()}})
				continue
			}
			_ = writeJSON(stdout, map[string]any{"ok": true, "transition": tr})
		case "observe":
			if cmd.Chunk == nil {
				_ = writeJSON(stdout, map[string]any{"ok": false, "error": apiError{Code: "invalid_command", Message: "observe requires chunk"}})
				continue
			}
			tr, err := drv.Observe(*cmd.Chunk)
			if err != nil {
				_ = writeJSON(stdout, map[string]any{"ok": false, "error": apiError{Code: driverErrorCode(err), Message: err.Error()}})
				continue
			}
			resp := map[string]any{"ok": true, "transition": tr}
			if len(debugEvents) > 0 {
				resp["debug_events"] = debugEvents
			}
			_ = writeJSON(stdout, resp)
		case "snapshot":
			_ = writeJSON(stdout, map[string]any{"ok": true, "transition": drv.Snapshot()})
		case "close":
			_ = writeJSON(stdout, map[string]any{"ok": true})
			return 0
		default:
			_ = writeJSON(stdout, map[string]any{"ok": false, "error": apiError{Code: "unsupported_op", Message: fmt.Sprintf("unsupported driver op %q", cmd.Op)}})
		}
	}
	if err := scanner.Err(); err != nil {
		return writeError(stdout, "stdin_read_error", err.Error(), 1)
	}
	return 0
}

func driverErrorCode(err error) string {
	if errors.Is(err, sessiondriver.ErrUnsupported) {
		return sessiondriver.ErrUnsupported.Error()
	}
	s := strings.TrimSpace(err.Error())
	if s != "" && !strings.ContainsAny(s, " \t\r\n:") {
		return s
	}
	return "driver_error"
}
