package agent

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/biaobiaobiao108/gogoclaw/pkg/bus"
	"github.com/biaobiaobiao108/gogoclaw/pkg/config"
	"github.com/biaobiaobiao108/gogoclaw/pkg/delegation"
)

func TestConversationTasksToolUsesOnlyRegisteredController(t *testing.T) {
	workspace := t.TempDir()
	store, err := delegation.Open(filepath.Join(workspace, "sessions"))
	if err != nil {
		t.Fatal(err)
	}
	service := delegation.New(store)
	if err = service.SetController(context.Background(), "control"); err != nil {
		t.Fatal(err)
	}
	if err = service.Attach(context.Background(), "control", "target", "Reports"); err != nil {
		t.Fatal(err)
	}
	if err = service.Attach(context.Background(), "control", "other", "Other work"); err != nil {
		t.Fatal(err)
	}
	if err = store.Close(); err != nil {
		t.Fatal(err)
	}
	tool := newConversationTasksTool(workspace)
	ordinary := withTurnState(context.Background(), &turnState{sessionKey: "ordinary"})
	if result := tool.Execute(ordinary, map[string]any{"action": "targets"}); !result.IsError {
		t.Fatal("ordinary conversation was allowed to enumerate control targets")
	}
	control := withTurnState(context.Background(), &turnState{sessionKey: "control"})
	targets := tool.Execute(control, map[string]any{"action": "targets"})
	if targets.IsError || !strings.Contains(targets.ForLLM, "Reports") || strings.Contains(targets.ForLLM, `"key":"ordinary"`) {
		t.Fatalf("targets = %#v", targets)
	}
	state := &turnState{sessionKey: "control"}
	control = withTurnState(context.Background(), state)
	created := tool.Execute(control, map[string]any{"action": "create", "target": "target", "instruction": "write the report", "idempotency_key": "request-1"})
	if created.IsError || !strings.Contains(created.ForLLM, `"state":"queued"`) {
		t.Fatalf("create = %#v", created)
	}
	var task delegation.Task
	if err = json.Unmarshal([]byte(created.ForLLM), &task); err != nil {
		t.Fatal(err)
	}
	state.opts.Dispatch.InboundContext = &bus.InboundContext{
		AuthorType:    bus.AuthorInternalBot,
		AuthorID:      "target",
		DeliveryScope: bus.DeliveryScopeInternalModel,
		Raw:           map[string]string{"task_id": task.ID},
	}
	redirected := tool.Execute(control, map[string]any{"action": "create", "target": "other", "instruction": "change another task"})
	if !redirected.IsError || !strings.Contains(redirected.ForLLM, "cannot redirect") {
		t.Fatalf("automatic follow-up redirected: %#v", redirected)
	}
	followup := tool.Execute(control, map[string]any{"action": "create", "instruction": "check the report"})
	if followup.IsError || !strings.Contains(followup.ForLLM, `"target":"target"`) {
		t.Fatalf("same-target follow-up = %#v", followup)
	}
}

func TestChannelRequestCannotEnumerateChannelWork(t *testing.T) {
	workspace := t.TempDir()
	cfg := config.DefaultConfig()
	cfg.Agents.List = []config.AgentConfig{{ID: "main", Default: true}, {ID: "support"}}
	cfg.Channels["telegram"].InternalBots = config.FlexibleStringSlice{"support"}
	tool := newConversationTasksToolWithConfig(workspace, cfg)
	ctx := context.Background()
	state := &turnState{sessionKey: "channel-session", channel: "telegram", chatID: "chat-1", agentID: "main"}
	turnCtx := withTurnState(ctx, state)
	created := tool.Execute(turnCtx, map[string]any{
		"action": "create", "bot": "support", "instruction": "inspect the report", "idempotency_key": "request-1",
	})
	if created.IsError {
		t.Fatalf("create = %#v", created)
	}
	var task delegation.Task
	if err := json.Unmarshal([]byte(created.ForLLM), &task); err != nil {
		t.Fatal(err)
	}
	if listed := tool.Execute(turnCtx, map[string]any{"action": "list"}); !listed.IsError {
		t.Fatalf("channel request listed previous work: %#v", listed)
	}
	if fetched := tool.Execute(turnCtx, map[string]any{"action": "get", "task_id": task.ID}); !fetched.IsError {
		t.Fatalf("channel request read previous work: %#v", fetched)
	}

	second := tool.Execute(turnCtx, map[string]any{
		"action": "create", "bot": "support", "instruction": "prepare the appendix", "idempotency_key": "request-2",
	})
	if second.IsError {
		t.Fatalf("second create = %#v", second)
	}
	var otherTask delegation.Task
	if err := json.Unmarshal([]byte(second.ForLLM), &otherTask); err != nil {
		t.Fatal(err)
	}
	state.opts.Dispatch.InboundContext = &bus.InboundContext{
		AuthorType:    bus.AuthorInternalBot,
		AuthorID:      "support",
		DeliveryScope: bus.DeliveryScopeInternalModel,
		Raw:           map[string]string{"task_id": task.ID},
	}
	if other := tool.Execute(turnCtx, map[string]any{"action": "get", "task_id": otherTask.ID}); !other.IsError {
		t.Fatalf("task result read unrelated work: %#v", other)
	}
	if own := tool.Execute(turnCtx, map[string]any{"action": "get", "task_id": task.ID}); own.IsError {
		t.Fatalf("task result did not read its own work: %#v", own)
	}
}
