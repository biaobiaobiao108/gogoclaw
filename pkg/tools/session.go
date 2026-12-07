package tools

import (
	"bytes"
	"errors"
	"io"
	"os"
	"sync"
	"time"

	"github.com/google/uuid"
)

const maxOutputBufferSize = 1 * 1024 * 1024 // 1MB

const outputTruncateMarker = "\n... [output truncated, exceeded 1MB]\n"

// PtyKeyMode represents arrow key encoding mode for PTY sessions.
// Programs send smkx/rmkx sequences to switch between CSI and SS3 modes.
type PtyKeyMode uint8

const (
	PtyKeyModeCSI PtyKeyMode = iota // triggered by rmkx (\x1b[?1l)
	PtyKeyModeSS3                   // triggered by smkx (\x1b[?1h)
)

const PtyKeyModeNotFound PtyKeyMode = 255

var (
	ErrSessionNotFound = errors.New("session not found")
	ErrSessionDone     = errors.New("session already completed")
	ErrProcessExited   = errors.New("process already exited")
	ErrPTYNotSupported = errors.New("PTY is not supported on this platform")
	ErrNoStdin         = errors.New("no stdin available")
)

type ProcessSession struct {
	mu                sync.Mutex
	writeMu           sync.Mutex
	killMu            sync.Mutex
	closeOnce         sync.Once
	finalizeOnce      sync.Once
	Owner             string
	ID                string
	PID               int
	Command           string
	PTY               bool
	Background        bool
	StartTime         int64
	doneTime          int64
	ExitCode          int
	Status            string
	TerminationReason string
	stdinWriter       io.WriteCloser
	outputBuffer      *bytes.Buffer
	outputTruncated   bool
	ptyMaster         *os.File
	timeoutTimer      *time.Timer

	// ptyKeyMode tracks arrow key encoding mode (CSI vs SS3)
	ptyKeyMode PtyKeyMode
}

func (s *ProcessSession) IsDone() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.Status == "done" || s.Status == "exited"
}

func (s *ProcessSession) GetPtyKeyMode() PtyKeyMode {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ptyKeyMode
}

func (s *ProcessSession) SetPtyKeyMode(mode PtyKeyMode) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ptyKeyMode = mode
}

func (s *ProcessSession) GetStatus() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.Status
}

func (s *ProcessSession) SetStatus(status string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Status = status
}

func (s *ProcessSession) GetExitCode() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ExitCode
}

func (s *ProcessSession) GetTerminationReason() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.TerminationReason
}

func (s *ProcessSession) SetExitCode(code int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ExitCode = code
}

func (s *ProcessSession) killProcess() error {
	return s.KillReason("killed")
}

func (s *ProcessSession) KillReason(reason string) error {
	return s.killReason(reason, killProcessGroup)
}

func (s *ProcessSession) killReason(reason string, kill func(int) error) error {
	s.killMu.Lock()
	defer s.killMu.Unlock()
	s.mu.Lock()
	if s.Status != "running" {
		s.mu.Unlock()
		return ErrSessionDone
	}

	pid := s.PID
	if pid <= 0 {
		s.mu.Unlock()
		return ErrSessionNotFound
	}
	s.mu.Unlock()
	if err := kill(pid); err != nil {
		return err
	}
	s.mu.Lock()
	if reason != "" && s.TerminationReason == "" {
		s.TerminationReason = reason
	}
	s.mu.Unlock()
	return nil
}

func (s *ProcessSession) Kill() error {
	return s.killProcess()
}

func (s *ProcessSession) Write(data string) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	s.mu.Lock()
	if s.Status != "running" {
		s.mu.Unlock()
		return ErrSessionDone
	}

	var writer io.Writer
	if s.PTY && s.ptyMaster != nil {
		writer = s.ptyMaster
	} else if s.stdinWriter != nil {
		writer = s.stdinWriter
	} else {
		s.mu.Unlock()
		return ErrNoStdin
	}
	s.mu.Unlock()

	_, err := writer.Write([]byte(data))
	return err
}

func (s *ProcessSession) Read() string {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.outputBuffer == nil || s.outputBuffer.Len() == 0 {
		return ""
	}

	data := s.outputBuffer.String()
	s.outputBuffer.Reset()
	s.outputTruncated = false
	return data
}

func (s *ProcessSession) appendOutput(source string, data []byte) {
	if len(data) == 0 {
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.outputBuffer == nil {
		s.outputBuffer = &bytes.Buffer{}
	}
	if s.outputBuffer.Len() >= maxOutputBufferSize {
		if !s.outputTruncated {
			s.outputBuffer.WriteString(outputTruncateMarker)
			s.outputTruncated = true
		}
		return
	}

	if source == "stderr" {
		data = append([]byte("[stderr] "), data...)
	}
	remaining := maxOutputBufferSize - s.outputBuffer.Len()
	if len(data) > remaining {
		_, _ = s.outputBuffer.Write(data[:remaining])
		if !s.outputTruncated {
			s.outputBuffer.WriteString(outputTruncateMarker)
			s.outputTruncated = true
		}
		return
	}
	_, _ = s.outputBuffer.Write(data)
}

// Close releases process I/O and timer resources. It does not terminate the
// process; KillReason handles that before closing the same resources.
func (s *ProcessSession) Close() {
	s.closeOnce.Do(func() {
		s.writeMu.Lock()
		s.mu.Lock()
		stdinWriter := s.stdinWriter
		s.stdinWriter = nil
		ptyMaster := s.ptyMaster
		s.ptyMaster = nil
		timer := s.timeoutTimer
		s.timeoutTimer = nil
		s.mu.Unlock()
		s.writeMu.Unlock()

		if timer != nil {
			timer.Stop()
		}
		if stdinWriter != nil {
			_ = stdinWriter.Close()
		}
		if ptyMaster != nil {
			_ = ptyMaster.Close()
		}
	})
}

func (s *ProcessSession) setDone(exitCode int, reason string) {
	s.killMu.Lock()
	defer s.killMu.Unlock()
	s.finalizeOnce.Do(func() {
		s.Close()

		s.mu.Lock()
		if reason != "" && s.TerminationReason == "" {
			s.TerminationReason = reason
		}
		switch s.TerminationReason {
		case "killed", "timeout", "shutdown":
			exitCode = -1
		}
		s.ExitCode = exitCode
		s.Status = "done"
		s.doneTime = time.Now().Unix()
		s.mu.Unlock()
	})
}

func (s *ProcessSession) terminationReason() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.TerminationReason
}

func (s *ProcessSession) completedAt() int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.doneTime > 0 {
		return s.doneTime
	}
	return s.StartTime
}

func (s *ProcessSession) setTimer(timer *time.Timer) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Status != "running" {
		timer.Stop()
		return
	}
	s.timeoutTimer = timer
}

func (s *ProcessSession) ToSessionInfo() SessionInfo {
	s.mu.Lock()
	defer s.mu.Unlock()

	return SessionInfo{
		ID:                s.ID,
		Command:           s.Command,
		Status:            s.Status,
		PID:               s.PID,
		StartedAt:         s.StartTime,
		ExitCode:          s.ExitCode,
		TerminationReason: s.TerminationReason,
	}
}

type SessionManager struct {
	mu       sync.RWMutex
	sessions map[string]*ProcessSession
	stopCh   chan struct{}
	stopOnce sync.Once
}

func NewSessionManager() *SessionManager {
	sm := &SessionManager{
		sessions: make(map[string]*ProcessSession),
		stopCh:   make(chan struct{}),
	}

	// Start cleaner goroutine - runs every 5 minutes, cleans up sessions done for >30 minutes
	go func() {
		ticker := time.NewTicker(5 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-sm.stopCh:
				return
			case <-ticker.C:
				sm.cleanupOldSessions()
			}
		}
	}()

	return sm
}

// Stop shuts down the cleanup goroutine and terminates all live sessions.
// Safe to call multiple times from concurrent goroutines.
func (sm *SessionManager) Stop() {
	sm.stopOnce.Do(func() {
		close(sm.stopCh)

		sm.mu.Lock()
		sessions := make([]*ProcessSession, 0, len(sm.sessions))
		for _, session := range sm.sessions {
			sessions = append(sessions, session)
		}
		clear(sm.sessions)
		sm.mu.Unlock()

		for _, session := range sessions {
			if session == nil {
				continue
			}
			if session.PID > 0 && !session.IsDone() {
				_ = session.KillReason("shutdown")
			} else {
				session.Close()
			}
		}
	})
}

// cleanupOldSessions removes sessions that are done and older than 30 minutes
func (sm *SessionManager) cleanupOldSessions() {
	sm.mu.Lock()
	cutoff := time.Now().Add(-30 * time.Minute)
	var stale []*ProcessSession
	for id, session := range sm.sessions {
		if session.IsDone() && session.completedAt() < cutoff.Unix() {
			delete(sm.sessions, id)
			stale = append(stale, session)
		}
	}
	sm.mu.Unlock()

	for _, session := range stale {
		session.Close()
	}
}

func (sm *SessionManager) Add(session *ProcessSession) {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	sm.sessions[session.ID] = session
}

func (sm *SessionManager) Get(sessionID string) (*ProcessSession, error) {
	sm.mu.RLock()
	defer sm.mu.RUnlock()

	session, ok := sm.sessions[sessionID]
	if !ok {
		return nil, ErrSessionNotFound
	}

	return session, nil
}

func (sm *SessionManager) Remove(sessionID string) {
	sm.mu.Lock()
	session := sm.sessions[sessionID]
	delete(sm.sessions, sessionID)
	sm.mu.Unlock()
	if session != nil {
		session.Close()
	}
}

func (sm *SessionManager) List() []SessionInfo {
	sm.mu.RLock()
	defer sm.mu.RUnlock()

	result := make([]SessionInfo, 0, len(sm.sessions))
	for _, session := range sm.sessions {
		result = append(result, session.ToSessionInfo())
	}

	return result
}

func generateSessionID() string {
	return uuid.New().String()[:8]
}
