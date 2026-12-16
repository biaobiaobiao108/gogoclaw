package agent

import (
	"context"
	"testing"
	"time"

	"github.com/biaobiaobiao108/gogoclaw/pkg/bus"
	"github.com/biaobiaobiao108/gogoclaw/pkg/config"
	runtimeevents "github.com/biaobiaobiao108/gogoclaw/pkg/events"
)

func TestAgentEventsSubscriptionFiltersByKind(t *testing.T) {
	cfg := &config.Config{
		Agents: config.AgentsConfig{
			Defaults: config.AgentDefaults{
				Workspace:         t.TempDir(),
				ModelName:         "test-model",
				MaxTokens:         4096,
				MaxToolIterations: 3,
			},
		},
	}
	al := NewAgentLoop(cfg, bus.NewMessageBus(), &simpleMockProvider{response: "ok"})
	t.Cleanup(al.Close)
	defer al.Close()

	eventsCh, cleanupSub := subscribeAgentEvents(t, al, runtimeevents.KindAgentTurnStart)
	defer cleanupSub()

	al.RuntimeEventBus().Publish(context.Background(), runtimeevents.Event{
		Kind:   runtimeevents.KindGatewayReady,
		Source: runtimeevents.Source{Component: "gateway"},
	})
	select {
	case evt := <-eventsCh:
		t.Fatalf("subscriber received filtered-out event: %s", evt.Kind)
	case <-time.After(50 * time.Millisecond):
	}

	al.RuntimeEventBus().Publish(context.Background(), runtimeevents.Event{
		Kind:   runtimeevents.KindAgentTurnStart,
		Source: runtimeevents.Source{Component: "agent", Name: "main"},
		Scope: runtimeevents.Scope{
			AgentID:    "main",
			TurnID:     "turn-1",
			SessionKey: "session-1",
			Channel:    "telegram",
			Account:    "bot-1",
			ChatID:     "chat-1",
			ChatType:   "private",
			TopicID:    "topic-1",
			SpaceID:    "space-1",
			SpaceType:  "dm",
			SenderID:   "sender-1",
			MessageID:  "message-1",
		},
		Payload: TurnStartPayload{UserMessage: "hello"},
	})

	evt := waitForEvent(t, eventsCh, 2*time.Second, nil)
	if evt.Kind != runtimeevents.KindAgentTurnStart {
		t.Fatalf("event kind = %q, want %q", evt.Kind, runtimeevents.KindAgentTurnStart)
	}
	if evt.Scope.Channel != "telegram" || evt.Scope.ChatID != "chat-1" || evt.Scope.MessageID != "message-1" {
		t.Fatalf("unexpected scope: %+v", evt.Scope)
	}
}
