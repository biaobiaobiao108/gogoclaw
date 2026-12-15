package harness

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/biaobiaobiao108/gogoclaw/pkg/agent"
	"github.com/biaobiaobiao108/gogoclaw/pkg/bus"
	runtimeevents "github.com/biaobiaobiao108/gogoclaw/pkg/events"
	"github.com/biaobiaobiao108/gogoclaw/pkg/session"
	"github.com/biaobiaobiao108/gogoclaw/pkg/tools"
)

func subscribe(ctx context.Context, loop *agent.AgentLoop, buffer int) (<-chan runtimeevents.Event, func(), error) {
	channel := loop.RuntimeEvents()
	if channel == nil {
		return nil, nil, errors.New("harness: runtime event bus is unavailable")
	}
	sub, events, err := channel.SubscribeChan(ctx, runtimeevents.SubscribeOptions{
		Name:         "harness",
		Buffer:       buffer,
		Concurrency:  runtimeevents.Locked,
		Backpressure: runtimeevents.Block,
	})
	if err != nil {
		return nil, nil, err
	}
	var once sync.Once
	stop := func() { once.Do(func() { _ = sub.Close() }) }
	return events, stop, nil
}

func scenarioMessages(scenario Scenario) []string {
	messages := make([]string, 0, len(scenario.Messages)+1)
	if strings.TrimSpace(scenario.UserMessage) != "" {
		messages = append(messages, scenario.UserMessage)
	}
	for _, message := range scenario.Messages {
		if strings.TrimSpace(message) != "" {
			messages = append(messages, message)
		}
	}
	return messages
}

func harnessSessionKey(scenario Scenario) string {
	sessionKey := strings.TrimSpace(scenario.SessionKey)
	if sessionKey == "" {
		sessionKey = "agent:main:harness:" + sanitizeSessionKey(scenario.Name)
	}
	return sessionKey
}

func configureScenarioSession(loop *agent.AgentLoop, workspace string, scenario Scenario) error {
	if scenario.Session == nil && scenario.SessionFault == nil {
		return nil
	}
	registry := loop.GetRegistry()
	defaultAgent := registry.GetDefaultAgent()
	if defaultAgent == nil {
		return errors.New("harness: default agent is unavailable")
	}
	store := scenario.Session
	if store == nil {
		store = session.NewSessionManager(workspace)
	}
	if scenario.SessionFault != nil {
		store = NewSessionFaultStore(store, scenario.SessionFault)
	}
	old := defaultAgent.Sessions
	defaultAgent.Sessions = store
	if old != nil && old != store {
		_ = old.Close()
	}
	return nil
}

func waitForContext(ctx context.Context, duration time.Duration) error {
	if duration <= 0 {
		return nil
	}
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func waitAsyncTools(ctx context.Context, scenarioTools []tools.Tool, scenarioTimeout time.Duration) error {
	timeout := scenarioTimeout
	if timeout <= 0 || timeout > 5*time.Second {
		timeout = 5 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	for _, tool := range scenarioTools {
		waiter, ok := tool.(interface{ Wait(context.Context) error })
		if !ok {
			continue
		}
		if err := waiter.Wait(ctx); err != nil {
			return fmt.Errorf("harness: wait for async tool %s: %w", tool.Name(), err)
		}
	}
	return nil
}

func drainInbound(channel <-chan bus.InboundMessage) []bus.InboundMessage {
	var messages []bus.InboundMessage
	for {
		select {
		case message, ok := <-channel:
			if !ok {
				return messages
			}
			messages = append(messages, message)
		default:
			return messages
		}
	}
}
