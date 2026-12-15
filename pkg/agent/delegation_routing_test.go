package agent

import (
	"testing"

	"github.com/biaobiaobiao108/gogoclaw/pkg/bus"
	"github.com/biaobiaobiao108/gogoclaw/pkg/config"
)

func TestResolveDelegationRouteUsesTaskBot(t *testing.T) {
	cfg := testCfg([]config.AgentConfig{
		{ID: "main", Default: true},
		{ID: "support"},
	})
	registry := NewAgentRegistry(cfg, &mockRegistryProvider{})
	al := &AgentLoop{}
	runtime := runtimeSnapshot{cfg: cfg, registry: registry}

	route, agent, err := al.resolveMessageRouteWithRuntime(bus.InboundMessage{
		Context: bus.InboundContext{
			Channel: "delegation",
			Raw:     map[string]string{"agent_id": "support"},
		},
		SessionKey: "agent:support:work:task-1",
	}, runtime)
	if err != nil {
		t.Fatal(err)
	}
	if route.AgentID != "support" || agent.ID != "support" {
		t.Fatalf("route = %#v, agent = %q; want support", route, agent.ID)
	}
	if route.External {
		t.Fatal("delegation work must not be treated as an external channel")
	}
}

func TestResolveDelegationRouteFallsBackToLegacyTargetKey(t *testing.T) {
	cfg := testCfg([]config.AgentConfig{
		{ID: "main", Default: true},
		{ID: "support"},
	})
	registry := NewAgentRegistry(cfg, &mockRegistryProvider{})
	al := &AgentLoop{}
	runtime := runtimeSnapshot{cfg: cfg, registry: registry}

	route, agent, err := al.resolveMessageRouteWithRuntime(bus.InboundMessage{
		Context:    bus.InboundContext{Channel: "delegation"},
		SessionKey: "agent:support:work:task-2",
	}, runtime)
	if err != nil {
		t.Fatal(err)
	}
	if route.AgentID != "support" || agent.ID != "support" {
		t.Fatalf("route = %#v, agent = %q; want support", route, agent.ID)
	}
}
