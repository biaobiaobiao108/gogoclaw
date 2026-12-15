package gateway

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/biaobiaobiao108/gogoclaw/pkg/agent"
	"github.com/biaobiaobiao108/gogoclaw/pkg/bus"
	_ "github.com/biaobiaobiao108/gogoclaw/pkg/channels/discord"
	_ "github.com/biaobiaobiao108/gogoclaw/pkg/channels/feishu"
	_ "github.com/biaobiaobiao108/gogoclaw/pkg/channels/pico"
	_ "github.com/biaobiaobiao108/gogoclaw/pkg/channels/qq"
	_ "github.com/biaobiaobiao108/gogoclaw/pkg/channels/telegram"
	_ "github.com/biaobiaobiao108/gogoclaw/pkg/channels/weixin"
	"github.com/biaobiaobiao108/gogoclaw/pkg/config"
	runtimeevents "github.com/biaobiaobiao108/gogoclaw/pkg/events"
	"github.com/biaobiaobiao108/gogoclaw/pkg/health"
	"github.com/biaobiaobiao108/gogoclaw/pkg/logger"
	"github.com/biaobiaobiao108/gogoclaw/pkg/providers"
)

func preCheckConfig(cfg *config.Config) error {
	if cfg.Gateway.Port <= 0 || cfg.Gateway.Port > 65535 {
		return fmt.Errorf("invalid gateway port: %d, port must be between 1 and 65535", cfg.Gateway.Port)
	}
	return nil
}

type gatewayStartupStatus struct {
	toolsCount      int
	skillsAvailable int
	skillsTotal     int
	logFields       map[string]any
}

func collectGatewayStartupStatus(startupInfo map[string]any) gatewayStartupStatus {
	status := gatewayStartupStatus{logFields: map[string]any{}}

	if toolsInfo, ok := startupInfo["tools"].(map[string]any); ok {
		if count, ok := startupInfoInt(toolsInfo["count"]); ok {
			status.toolsCount = count
			status.logFields["tools_count"] = count
		}
	}

	if skillsInfo, ok := startupInfo["skills"].(map[string]any); ok {
		if total, ok := startupInfoInt(skillsInfo["total"]); ok {
			status.skillsTotal = total
			status.logFields["skills_total"] = total
		}
		if available, ok := startupInfoInt(skillsInfo["available"]); ok {
			status.skillsAvailable = available
			status.logFields["skills_available"] = available
		}
	}

	return status
}

func startupInfoInt(value any) (int, bool) {
	switch v := value.(type) {
	case int:
		return v, true
	case int32:
		return int(v), true
	case int64:
		return int(v), true
	case float32:
		return int(v), true
	case float64:
		return int(v), true
	default:
		return 0, false
	}
}

func executeReload(
	ctx context.Context,
	agentLoop *agent.AgentLoop,
	newCfg *config.Config,
	provider *providers.LLMProvider,
	runningServices *services,
	msgBus *bus.MessageBus,
	allowEmptyStartup bool,
	debug bool,
) (err error) {
	startedAt := time.Now()
	healthServer := runningServices.HealthServer
	if healthServer != nil {
		healthServer.SetReady(false)
		healthServer.RegisterCheck("reload", func() (bool, string) { return false, "configuration reload in progress" })
	}
	publishGatewayEvent(agentLoop, runtimeevents.KindGatewayReloadStarted, startedAt, nil)
	defer runningServices.reloading.Store(false)
	defer func() {
		if err != nil {
			component := "runtime services"
			var failure *reloadFailure
			if errors.As(err, &failure) {
				component = failure.component
			}
			setFailedReloadCheck(healthServer, component)
			publishGatewayEvent(agentLoop, runtimeevents.KindGatewayReloadFailed, startedAt,
				errors.New("configuration reload failed: "+component))
			return
		}
		if healthServer != nil {
			runningServices.recordConfigRevision(newCfg)
			healthServer.RegisterCheck("reload", func() (bool, string) { return true, "configuration applied" })
			healthServer.SetReady(true)
		}
		publishGatewayEvent(agentLoop, runtimeevents.KindGatewayReloadCompleted, startedAt, nil)
	}()

	err = handleConfigReload(ctx, agentLoop, newCfg, provider, runningServices, msgBus, allowEmptyStartup, debug)
	return err
}

type reloadFailure struct {
	component string
	err       error
}

func (s *services) recordConfigRevision(cfg *config.Config) {
	s.HealthServer.RegisterCheck("config_revision", func() (bool, string) {
		return true, cfg.FileRevisionProof(s.authToken)
	})
}

func (e *reloadFailure) Error() string { return fmt.Sprintf("reload %s: %v", e.component, e.err) }
func (e *reloadFailure) Unwrap() error { return e.err }

func setFailedReloadCheck(server *health.Server, component string) {
	if server != nil {
		server.RegisterCheck("reload", func() (bool, string) {
			return false, "configuration reload failed: " + component
		})
		server.SetReady(false)
	}
}

func createStartupProvider(
	cfg *config.Config,
	allowEmptyStartup bool,
) (providers.LLMProvider, error) {
	modelName := cfg.Agents.Defaults.GetModelName()
	if modelName == "" && allowEmptyStartup {
		reason := "no default model configured; gateway started in limited mode"
		fmt.Printf("⚠ Warning: %s\n", reason)
		logger.WarnCF("gateway", "Gateway started without default model", map[string]any{
			"limited_mode": true,
		})
		return &startupBlockedProvider{reason: reason}, nil
	}

	provider, _, err := providers.CreateProvider(cfg)
	if err != nil {
		return nil, err
	}
	return provider, nil
}
