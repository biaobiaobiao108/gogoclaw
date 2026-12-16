package api

import (
	"strings"

	"github.com/biaobiaobiao108/gogoclaw/pkg/config"
)

const redactedRuntimeSecret = "[NOT_HERE]"

func redactedConfigForResponse(cfg *config.Config) *config.Config {
	if cfg == nil {
		return nil
	}
	clone := *cfg

	if cfg.ModelList != nil {
		clone.ModelList = make([]*config.ModelConfig, len(cfg.ModelList))
		for i, model := range cfg.ModelList {
			if model == nil {
				continue
			}
			modelCopy := *model
			modelCopy.CustomHeaders = redactAllStringMapValues(model.CustomHeaders)
			modelCopy.ExtraBody = redactSensitiveAnyMap(model.ExtraBody)
			clone.ModelList[i] = &modelCopy
		}
	}

	clone.Hooks.Processes = make(map[string]config.ProcessHookConfig, len(cfg.Hooks.Processes))
	for name, process := range cfg.Hooks.Processes {
		process.Env = redactAllStringMapValues(process.Env)
		clone.Hooks.Processes[name] = process
	}

	clone.Tools.MCP.Servers = make(map[string]config.MCPServerConfig, len(cfg.Tools.MCP.Servers))
	for name, server := range cfg.Tools.MCP.Servers {
		server.Env = redactAllStringMapValues(server.Env)
		server.Headers = redactAllStringMapValues(server.Headers)
		clone.Tools.MCP.Servers[name] = server
	}

	return &clone
}

func redactAllStringMapValues(values map[string]string) map[string]string {
	if values == nil {
		return nil
	}
	result := make(map[string]string, len(values))
	for key, value := range values {
		if value == "" {
			result[key] = ""
			continue
		}
		result[key] = redactedRuntimeSecret
	}
	return result
}

func redactSensitiveAnyMap(values map[string]any) map[string]any {
	if values == nil {
		return nil
	}
	result := make(map[string]any, len(values))
	for key, value := range values {
		if isSensitiveRuntimeKey(key) {
			result[key] = redactedSecretValue(value)
			continue
		}
		result[key] = redactSensitiveAnyValue(value)
	}
	return result
}

func redactSensitiveAnyValue(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		return redactSensitiveAnyMap(typed)
	case []any:
		result := make([]any, len(typed))
		for i, item := range typed {
			result[i] = redactSensitiveAnyValue(item)
		}
		return result
	default:
		return value
	}
}

func redactedSecretValue(value any) any {
	if value == nil {
		return nil
	}
	if text, ok := value.(string); ok && text == "" {
		return ""
	}
	return redactedRuntimeSecret
}

func isSensitiveRuntimeKey(raw string) bool {
	key := strings.ToLower(strings.TrimSpace(raw))
	key = strings.NewReplacer("-", "_", " ", "_").Replace(key)
	compact := strings.ReplaceAll(key, "_", "")
	switch compact {
	case "authorization", "proxyauthorization", "cookie", "setcookie",
		"token", "apikey", "secret", "clientsecret", "auth",
		"password", "passwd", "credential", "credentials",
		"accesskey", "privatekey":
		return true
	}
	for _, marker := range []string{
		"apikey", "accesstoken", "authtoken", "refreshtoken", "idtoken",
		"secret", "password", "credential", "privatekey",
	} {
		if strings.Contains(compact, marker) {
			return true
		}
	}
	return strings.HasSuffix(key, "_token") || strings.HasPrefix(key, "token_") ||
		strings.HasSuffix(key, "_auth") || strings.HasPrefix(key, "auth_")
}

func restoreRedactedStringMap(incoming, existing map[string]string) map[string]string {
	if incoming == nil {
		return nil
	}
	result := make(map[string]string, len(incoming))
	for key, value := range incoming {
		if value == redactedRuntimeSecret {
			stored, ok := existing[key]
			if !ok {
				continue
			}
			result[key] = stored
			continue
		}
		result[key] = value
	}
	return result
}

func restoreRedactedAnyMap(incoming, existing map[string]any) map[string]any {
	if incoming == nil {
		return nil
	}
	result := make(map[string]any, len(incoming))
	for key, value := range incoming {
		stored, hasStored := existing[key]
		if text, ok := value.(string); ok && text == redactedRuntimeSecret {
			if hasStored {
				result[key] = cloneRuntimeSecretValue(stored)
			}
			continue
		}
		if incomingMap, ok := value.(map[string]any); ok {
			storedMap, _ := stored.(map[string]any)
			result[key] = restoreRedactedAnyMap(incomingMap, storedMap)
			continue
		}
		if incomingSlice, ok := value.([]any); ok {
			storedSlice, _ := stored.([]any)
			result[key] = restoreRedactedAnySlice(incomingSlice, storedSlice)
			continue
		}
		result[key] = value
	}
	return result
}

func restoreRedactedAnySlice(incoming, existing []any) []any {
	result := make([]any, len(incoming))
	for i, value := range incoming {
		var stored any
		if i < len(existing) {
			stored = existing[i]
		}
		if text, ok := value.(string); ok && text == redactedRuntimeSecret {
			result[i] = cloneRuntimeSecretValue(stored)
			continue
		}
		switch typed := value.(type) {
		case map[string]any:
			storedMap, _ := stored.(map[string]any)
			result[i] = restoreRedactedAnyMap(typed, storedMap)
		case []any:
			storedSlice, _ := stored.([]any)
			result[i] = restoreRedactedAnySlice(typed, storedSlice)
		default:
			result[i] = value
		}
	}
	return result
}

func cloneRuntimeSecretValue(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		clone := make(map[string]any, len(typed))
		for key, item := range typed {
			clone[key] = cloneRuntimeSecretValue(item)
		}
		return clone
	case []any:
		clone := make([]any, len(typed))
		for i, item := range typed {
			clone[i] = cloneRuntimeSecretValue(item)
		}
		return clone
	default:
		return value
	}
}

func restoreRedactedConfigRuntimeSecrets(dst, src *config.Config) {
	if dst == nil || src == nil {
		return
	}
	for i, model := range dst.ModelList {
		if model == nil || i >= len(src.ModelList) || src.ModelList[i] == nil {
			continue
		}
		stored := src.ModelList[i]
		model.CustomHeaders = restoreRedactedStringMap(model.CustomHeaders, stored.CustomHeaders)
		model.ExtraBody = restoreRedactedAnyMap(model.ExtraBody, stored.ExtraBody)
	}
	for name, process := range dst.Hooks.Processes {
		stored, ok := src.Hooks.Processes[name]
		if !ok {
			continue
		}
		process.Env = restoreRedactedStringMap(process.Env, stored.Env)
		dst.Hooks.Processes[name] = process
	}
	for name, server := range dst.Tools.MCP.Servers {
		stored, ok := src.Tools.MCP.Servers[name]
		if !ok {
			continue
		}
		server.Env = restoreRedactedStringMap(server.Env, stored.Env)
		server.Headers = restoreRedactedStringMap(server.Headers, stored.Headers)
		dst.Tools.MCP.Servers[name] = server
	}
}
