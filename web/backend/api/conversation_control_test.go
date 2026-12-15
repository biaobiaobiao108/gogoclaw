package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/biaobiaobiao108/gogoclaw/pkg/bus"
	"github.com/biaobiaobiao108/gogoclaw/pkg/delegation"
	"github.com/biaobiaobiao108/gogoclaw/pkg/memory"
	"github.com/biaobiaobiao108/gogoclaw/pkg/providers"
)

func TestConversationControlBindsOnlyWebWorkSessions(t *testing.T) {
	workspace := t.TempDir()
	configPath := filepath.Join(workspace, "config.json")
	configJSON, _ := json.Marshal(map[string]any{"agents": map[string]any{"defaults": map[string]any{"workspace": workspace}}})
	if err := os.WriteFile(configPath, configJSON, 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := memory.NewSQLiteStore(filepath.Join(workspace, "sessions"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	for _, fixture := range []struct{ key, chat string }{
		{"control-key", "control-chat"},
		{"target-key", "target-chat"},
	} {
		scope := []byte(`{"version":1,"agent_id":"main","channel":"pico","dimensions":["chat","sender"],"values":{"chat":"pico:` + fixture.chat + `","sender":"` + fixture.key + `-user"}}`)
		if err = store.UpsertSessionMeta(context.Background(), fixture.key, scope, nil); err != nil {
			t.Fatal(err)
		}
		if err = store.AddMessage(context.Background(), fixture.key, "user", "hello"); err != nil {
			t.Fatal(err)
		}
		if err = store.SetSummary(context.Background(), fixture.key, "fixture"); err != nil {
			t.Fatal(err)
		}
	}
	handler := NewHandler(configPath)
	mux := http.NewServeMux()
	handler.registerConversationControlRoutes(mux)
	perform := func(method, path string, body any) *httptest.ResponseRecorder {
		var payload []byte
		if body != nil {
			payload, _ = json.Marshal(body)
		}
		recorder := httptest.NewRecorder()
		mux.ServeHTTP(recorder, httptest.NewRequest(method, path, bytes.NewReader(payload)))
		return recorder
	}
	if response := perform(http.MethodPost, "/api/control/controllers", map[string]string{"session_key": "control-key"}); response.Code != http.StatusCreated {
		t.Fatalf("set controller = %d %s", response.Code, response.Body.String())
	}
	response := perform(http.MethodPost, "/api/control/links", map[string]string{"controller_key": "control-key", "target_key": "target-key"})
	if response.Code != http.StatusCreated {
		t.Fatalf("attach = %d %s", response.Code, response.Body.String())
	}
	response = perform(http.MethodGet, "/api/control/tasks?controller=control-key", nil)
	if response.Code != http.StatusOK || string(response.Body.Bytes()) != "[]\n" {
		t.Fatalf("list = %d %q", response.Code, response.Body.String())
	}
	if response = perform(http.MethodPost, "/api/control/controllers", map[string]string{"session_key": "not-a-pico-session"}); response.Code != http.StatusForbidden {
		t.Fatalf("invalid controller = %d %s", response.Code, response.Body.String())
	}
}

func TestDelegatedMessagesKeepExplicitInternalAuthors(t *testing.T) {
	messages := []providers.Message{
		{Role: "user", Content: delegation.InstructionPrefix + "write the report"},
		{Role: "user", Content: delegation.ResultNotificationPrefix + " Task ID: task_1"},
		{Role: "user", Content: "The report is ready.", AuthorType: string(bus.AuthorInternalBot), AuthorID: "support", DeliveryScope: bus.DeliveryScopeInternalModel},
	}
	visible := detailSessionMessages("target", messages, 0)
	if len(visible) != 3 {
		t.Fatalf("delegated messages = %#v", visible)
	}
	if visible[0].Author != string(bus.AuthorMainBot) || visible[0].Content != "write the report" {
		t.Fatalf("legacy delegated instruction = %#v", visible[0])
	}
	if visible[1].Author != string(bus.AuthorSystem) || visible[1].DeliveryScope != bus.DeliveryScopeInternalModel ||
		!strings.Contains(visible[1].Content, "Task ID: task_1") {
		t.Fatalf("legacy result notification = %#v", visible[1])
	}
	if visible[2].Author != string(bus.AuthorInternalBot) || visible[2].AuthorID != "support" ||
		visible[2].DeliveryScope != bus.DeliveryScopeInternalModel || visible[2].Content != "The report is ready." {
		t.Fatalf("explicit internal result = %#v", visible[2])
	}
}
