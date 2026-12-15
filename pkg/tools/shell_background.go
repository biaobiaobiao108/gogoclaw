package tools

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"runtime/debug"
	"strings"
	"time"

	"github.com/creack/pty"

	"github.com/biaobiaobiao108/gogoclaw/pkg/credential"
	"github.com/biaobiaobiao108/gogoclaw/pkg/isolation"
	"github.com/biaobiaobiao108/gogoclaw/pkg/logger"
)

func (t *ExecTool) runBackground(
	ctx context.Context,
	command, cwd string,
	ptyEnabled bool,
	timeout time.Duration,
) *ToolResult {
	sessionCtx := context.Background()
	if ctx != nil {
		sessionCtx = ctx
	}
	sessionID := generateSessionID()
	session := &ProcessSession{
		ID:           sessionID,
		Owner:        execOwner(sessionCtx),
		Command:      command,
		PTY:          ptyEnabled,
		Background:   true,
		outputBuffer: &bytes.Buffer{},
		StartTime:    time.Now().Unix(),
		Status:       "running",
		ptyKeyMode:   PtyKeyModeCSI,
	}

	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", command)
	} else {
		cmd = exec.Command("sh", "-c", command)
	}
	cmd.Env = credential.FilterChildEnv(os.Environ())
	if cwd != "" {
		cmd.Dir = cwd
	}

	prepareCommandForTermination(cmd)

	var stdinWriter io.WriteCloser
	var ptyMaster *os.File

	if ptyEnabled {
		ptmx, tty, err := pty.Open()
		if err != nil {
			return ErrorResult(fmt.Sprintf("failed to create PTY: %v", err))
		}

		cmd.Stdin = tty
		cmd.Stdout = tty
		cmd.Stderr = tty

		// For PTY, we need Setsid to create a new session.
		// Note: Setsid and Setpgid conflict, so we must replace SysProcAttr entirely.
		setSysProcAttrForPty(cmd)

		if err := isolation.Start(cmd); err != nil {
			_ = tty.Close()
			_ = ptmx.Close()
			return ErrorResult(fmt.Sprintf("failed to start command: %v", err))
		}
		// The child owns its slave descriptor after Start. Keeping the parent
		// copy open prevents the PTY reader from observing EOF.
		_ = tty.Close()
		session.ptyMaster = ptmx
		ptyMaster = ptmx
	} else {
		var err error
		stdinWriter, err = cmd.StdinPipe()
		if err != nil {
			return ErrorResult(fmt.Sprintf("failed to create stdin pipe: %v", err))
		}
		cmd.Stdout = processOutputWriter{session: session, source: "stdout"}
		cmd.Stderr = processOutputWriter{session: session, source: "stderr"}
		session.stdinWriter = stdinWriter
		if err := isolation.Start(cmd); err != nil {
			_ = stdinWriter.Close()
			return ErrorResult(fmt.Sprintf("failed to start command: %v", err))
		}
	}

	session.PID = cmd.Process.Pid
	t.sessionManager.Add(session)
	if timeout > 0 {
		timer := time.AfterFunc(timeout, func() {
			_ = session.KillReason("timeout")
		})
		session.setTimer(timer)
	}

	if ptyEnabled && ptyMaster != nil {
		master := ptyMaster
		readerDone := make(chan struct{})
		go func() {
			defer func() {
				if r := recover(); r != nil {
					logger.ErrorCF("shell", "PTY cmd.Wait goroutine panic recovered",
						map[string]any{
							"panic": fmt.Sprintf("%v", r),
							"stack": string(debug.Stack()),
						})
					session.setDone(-1, "failed")
				}
			}()
			err := cmd.Wait()
			exitCode := -1
			if cmd.ProcessState != nil {
				exitCode = cmd.ProcessState.ExitCode()
			}
			reason := session.terminationReason()
			if reason == "" {
				if err == nil {
					reason = "exited"
				} else {
					reason = "failed"
				}
			}
			// Drain output before closing the master. A descendant may keep the slave
			// open, so bound the wait after the command itself exits.
			select {
			case <-readerDone:
			case <-time.After(time.Second):
				session.Close()
				<-readerDone
			}
			session.setDone(exitCode, reason)
		}()

		go func() {
			defer close(readerDone)
			defer func() {
				if r := recover(); r != nil {
					logger.ErrorCF("shell", "PTY read goroutine panic recovered",
						map[string]any{
							"panic": fmt.Sprintf("%v", r),
							"stack": string(debug.Stack()),
						})
				}
			}()
			buf := make([]byte, 4096)
			for {
				n, err := master.Read(buf)
				if n > 0 {
					raw := string(buf[:n])
					if mode := detectPtyKeyMode(raw); mode != PtyKeyModeNotFound && mode != session.GetPtyKeyMode() {
						session.SetPtyKeyMode(mode)
					}
					session.appendOutput("pty", buf[:n])
				}
				if err != nil {
					break
				}
			}
		}()
	} else {
		go func() {
			defer func() {
				if r := recover(); r != nil {
					logger.ErrorCF("shell", "pipe read goroutine panic recovered",
						map[string]any{
							"panic": fmt.Sprintf("%v", r),
							"stack": string(debug.Stack()),
						})
				}
			}()
			err := cmd.Wait()
			exitCode := -1
			if cmd.ProcessState != nil {
				exitCode = cmd.ProcessState.ExitCode()
			}
			reason := session.terminationReason()
			if reason == "" {
				if err == nil {
					reason = "exited"
				} else {
					reason = "failed"
				}
			}
			session.setDone(exitCode, reason)
		}()
	}

	resp := ExecResponse{
		SessionID: sessionID,
		Status:    "running",
	}
	data, err := json.Marshal(resp)
	if err != nil {
		return ErrorResult(err.Error())
	}
	return &ToolResult{
		ForLLM:  string(data),
		ForUser: fmt.Sprintf("Session %s started", sessionID),
		IsError: false,
	}
}

func execOwner(ctx context.Context) string {
	return strings.Join([]string{ToolAgentID(ctx), ToolSessionKey(ctx), ToolChannel(ctx), ToolChatID(ctx)}, "\x00")
}

func (t *ExecTool) executeListForOwner(ctx context.Context) *ToolResult {
	sessions := t.sessionManager.List()
	filtered := sessions[:0]
	for _, info := range sessions {
		process, err := t.sessionManager.Get(info.ID)
		if err == nil && process.Owner == execOwner(ctx) {
			filtered = append(filtered, info)
		}
	}
	data, err := json.Marshal(ExecResponse{Sessions: filtered})
	if err != nil {
		return ErrorResult(err.Error())
	}
	return &ToolResult{ForLLM: string(data), ForUser: fmt.Sprintf("%d active sessions", len(filtered))}
}

func (t *ExecTool) executePoll(args map[string]any) *ToolResult {
	sessionID, ok := args["sessionId"].(string)
	if !ok {
		return ErrorResult("sessionId is required")
	}

	session, err := t.sessionManager.Get(sessionID)
	if err != nil {
		if errors.Is(err, ErrSessionNotFound) {
			return ErrorResult(fmt.Sprintf("session not found: %s", sessionID))
		}
		return ErrorResult(err.Error())
	}

	resp := ExecResponse{
		SessionID: sessionID,
		Status:    session.GetStatus(),
		ExitCode:  session.GetExitCode(),
		Reason:    session.GetTerminationReason(),
	}
	data, err := json.Marshal(resp)
	if err != nil {
		return ErrorResult(err.Error())
	}
	return &ToolResult{
		ForLLM:  string(data),
		IsError: false,
	}
}

func (t *ExecTool) executeRead(args map[string]any) *ToolResult {
	sessionID, ok := args["sessionId"].(string)
	if !ok {
		return ErrorResult("sessionId is required")
	}

	session, err := t.sessionManager.Get(sessionID)
	if err != nil {
		if errors.Is(err, ErrSessionNotFound) {
			return ErrorResult(fmt.Sprintf("session not found: %s", sessionID))
		}
		return ErrorResult(err.Error())
	}

	output := session.Read()

	resp := ExecResponse{
		SessionID: sessionID,
		Output:    output,
		Status:    session.GetStatus(),
		Reason:    session.GetTerminationReason(),
	}
	data, err := json.Marshal(resp)
	if err != nil {
		return ErrorResult(err.Error())
	}
	return &ToolResult{
		ForLLM:  string(data),
		IsError: false,
	}
}

func (t *ExecTool) executeWrite(args map[string]any) *ToolResult {
	sessionID, ok := args["sessionId"].(string)
	if !ok {
		return ErrorResult("sessionId is required")
	}

	data, ok := args["data"].(string)
	if !ok {
		return ErrorResult("data is required")
	}

	session, err := t.sessionManager.Get(sessionID)
	if err != nil {
		if errors.Is(err, ErrSessionNotFound) {
			return ErrorResult(fmt.Sprintf("session not found: %s", sessionID))
		}
		return ErrorResult(err.Error())
	}

	if session.IsDone() {
		return ErrorResult(fmt.Sprintf("process already exited with code %d", session.GetExitCode()))
	}

	if err = session.Write(data); err != nil {
		if errors.Is(err, ErrSessionDone) {
			return ErrorResult(fmt.Sprintf("process already exited with code %d", session.GetExitCode()))
		}
		return ErrorResult(fmt.Sprintf("failed to write to session: %v", err))
	}

	resp := ExecResponse{
		SessionID: sessionID,
		Status:    session.GetStatus(),
	}
	respData, err := json.Marshal(resp)
	if err != nil {
		return ErrorResult(err.Error())
	}
	return &ToolResult{
		ForLLM:  string(respData),
		IsError: false,
	}
}

func (t *ExecTool) executeKill(args map[string]any) *ToolResult {
	sessionID, ok := args["sessionId"].(string)
	if !ok {
		return ErrorResult("sessionId is required")
	}

	session, err := t.sessionManager.Get(sessionID)
	if err != nil {
		if errors.Is(err, ErrSessionNotFound) {
			return ErrorResult(fmt.Sprintf("session not found: %s", sessionID))
		}
		return ErrorResult(err.Error())
	}

	if session.IsDone() {
		return ErrorResult(fmt.Sprintf("process already exited with code %d", session.GetExitCode()))
	}

	if err = session.Kill(); err != nil {
		return ErrorResult(fmt.Sprintf("failed to kill session: %v", err))
	}

	t.sessionManager.Remove(sessionID)

	resp := ExecResponse{
		SessionID: sessionID,
		Status:    "done",
		Reason:    session.GetTerminationReason(),
	}
	data, err := json.Marshal(resp)
	if err != nil {
		return ErrorResult(err.Error())
	}
	return &ToolResult{
		ForLLM:  string(data),
		ForUser: fmt.Sprintf("Session %s killed", sessionID),
		IsError: false,
	}
}
