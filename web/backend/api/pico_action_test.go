package api

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gorilla/websocket"

	"github.com/biaobiaobiao108/gogoclaw/pkg/config"
	ppid "github.com/biaobiaobiao108/gogoclaw/pkg/pid"
)

func setupPicoSocketActionHandler(t *testing.T, handle func(*websocket.Conn)) *Handler {
	t.Helper()
	workspace := t.TempDir()
	t.Setenv("GOGOCLAW_HOME", filepath.Join(workspace, "home"))
	upgrader := websocket.Upgrader{
		Subprotocols: []string{"token.ui-token"},
		CheckOrigin:  func(*http.Request) bool { return true },
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.Header.Get(protocolKey), "token.ui-token") {
			return
		}
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		handle(conn)
	}))
	t.Cleanup(server.Close)

	configPath := filepath.Join(workspace, "config.json")
	cfg := config.DefaultConfig()
	cfg.Agents.Defaults.Workspace = workspace
	cfg.Gateway.Host = "127.0.0.1"
	cfg.Gateway.Port = mustGatewayTestPort(t, server.URL)
	if err := config.SaveConfig(configPath, cfg); err != nil {
		t.Fatal(err)
	}

	gateway.mu.Lock()
	origCmd := gateway.cmd
	origPID := gateway.pidData
	origToken := gateway.picoToken
	origStatus := gateway.runtimeStatus
	proc, err := os.FindProcess(os.Getpid())
	if err != nil {
		gateway.mu.Unlock()
		t.Fatal(err)
	}
	gateway.cmd = &exec.Cmd{Process: proc}
	gateway.pidData = &ppid.PidFileData{PID: os.Getpid(), Host: cfg.Gateway.Host, Port: cfg.Gateway.Port}
	gateway.picoToken = "ui-token"
	setGatewayRuntimeStatusLocked("running")
	gateway.mu.Unlock()
	t.Cleanup(func() {
		gateway.mu.Lock()
		gateway.cmd = origCmd
		gateway.pidData = origPID
		gateway.picoToken = origToken
		gateway.runtimeStatus = origStatus
		gateway.mu.Unlock()
	})
	return NewHandler(configPath)
}

func TestRespondPicoApprovalProtocol(t *testing.T) {
	requests := make(chan picoSocketMessage, 1)
	handler := setupPicoSocketActionHandler(t, func(conn *websocket.Conn) {
		var request picoSocketMessage
		if err := conn.ReadJSON(&request); err != nil {
			return
		}
		requests <- request
		_ = conn.WriteJSON(picoSocketMessage{
			Type: "approval.ack", ID: "approval-1", Payload: map[string]any{"approval_id": "approval-1"},
		})
	})
	if err := handler.respondPicoApproval(t.Context(), "sk_v1_channel", "approval-1", true); err != nil {
		t.Fatalf("respondPicoApproval() error = %v", err)
	}
	request := <-requests
	if request.Type != "approval.respond" || request.ID != "approval-1" ||
		stringPayload(request.Payload, "approval_id") != "approval-1" || request.Payload["approve"] != true ||
		stringPayload(request.Payload, "scope") != "once" {
		t.Fatalf("approval request = %#v", request)
	}
}

func TestRespondPicoApprovalProtocolError(t *testing.T) {
	handler := setupPicoSocketActionHandler(t, func(conn *websocket.Conn) {
		var request picoSocketMessage
		if err := conn.ReadJSON(&request); err != nil {
			return
		}
		_ = conn.WriteJSON(picoSocketMessage{
			Type: "error", Payload: map[string]any{"code": "approval_failed", "message": "request is closed"},
		})
	})
	err := handler.respondPicoApproval(t.Context(), "sk_v1_channel", "approval-1", false)
	var actionErr *inboxActionError
	if !errors.As(err, &actionErr) || actionErr.status != http.StatusConflict ||
		!strings.Contains(err.Error(), "approval_failed") {
		t.Fatalf("respondPicoApproval() error = %#v", err)
	}
}

func TestSendPicoTaskActionProtocol(t *testing.T) {
	for _, action := range []string{"stop", "resume_answer"} {
		t.Run(action, func(t *testing.T) {
			requests := make(chan picoSocketMessage, 1)
			handler := setupPicoSocketActionHandler(t, func(conn *websocket.Conn) {
				var request picoSocketMessage
				if err := conn.ReadJSON(&request); err != nil {
					return
				}
				requests <- request
				_ = conn.WriteJSON(picoSocketMessage{
					Type: "message.ack", Payload: map[string]any{"request_id": request.ID, "status": "accepted"},
				})
			})
			if err := handler.sendPicoTaskAction(t.Context(), "sk_v1_channel", action); err != nil {
				t.Fatalf("sendPicoTaskAction() error = %v", err)
			}
			request := <-requests
			if request.Type != "message.send" || request.ID == "" ||
				stringPayload(request.Payload, "task_action") != action {
				t.Fatalf("task action request = %#v", request)
			}
		})
	}
}
