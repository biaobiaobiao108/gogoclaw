package openclaw

import (
	"encoding/json"

	"github.com/biaobiaobiao108/gogoclaw/pkg/config"
)

func (c *OpenClawConfig) convertChannels(warnings *[]string) ChannelsConfig {
	channels := ChannelsConfig{}

	if c.Channels == nil {
		return channels
	}

	if c.Channels.Telegram != nil {
		enabled := c.Channels.Telegram.Enabled == nil || *c.Channels.Telegram.Enabled
		useMarkdownV2 := c.Channels.Telegram.UseMarkdownV2 != nil && *c.Channels.Telegram.UseMarkdownV2
		channels.Telegram = TelegramConfig{
			Enabled:       enabled,
			AllowFrom:     c.Channels.Telegram.AllowFrom,
			UseMarkdownV2: useMarkdownV2,
		}
		if c.Channels.Telegram.BotToken != nil {
			channels.Telegram.Token = *c.Channels.Telegram.BotToken
		}
	}

	if c.Channels.Discord != nil {
		enabled := c.Channels.Discord.Enabled == nil || *c.Channels.Discord.Enabled
		channels.Discord = DiscordConfig{
			Enabled:   enabled,
			AllowFrom: c.Channels.Discord.AllowFrom,
		}
		if c.Channels.Discord.Token != nil {
			channels.Discord.Token = *c.Channels.Discord.Token
		}
	}

	if c.Channels.Slack != nil {
		enabled := c.Channels.Slack.Enabled == nil || *c.Channels.Slack.Enabled
		channels.Slack = SlackConfig{
			Enabled:   enabled,
			AllowFrom: c.Channels.Slack.AllowFrom,
		}
		if c.Channels.Slack.BotToken != nil {
			channels.Slack.BotToken = *c.Channels.Slack.BotToken
		}
		if c.Channels.Slack.AppToken != nil {
			channels.Slack.AppToken = *c.Channels.Slack.AppToken
		}
	}

	if c.Channels.WhatsApp != nil {
		enabled := c.Channels.WhatsApp.Enabled == nil || *c.Channels.WhatsApp.Enabled
		channels.WhatsApp = WhatsAppConfig{
			Enabled:   enabled,
			AllowFrom: c.Channels.WhatsApp.AllowFrom,
		}
		if c.Channels.WhatsApp.BridgeURL != nil {
			channels.WhatsApp.BridgeURL = *c.Channels.WhatsApp.BridgeURL
		}
	}

	if c.Channels.Feishu != nil {
		enabled := c.Channels.Feishu.Enabled == nil || *c.Channels.Feishu.Enabled
		channels.Feishu = FeishuConfig{
			Enabled:   enabled,
			AllowFrom: c.Channels.Feishu.AllowFrom,
		}
		if c.Channels.Feishu.AppID != nil {
			channels.Feishu.AppID = *c.Channels.Feishu.AppID
		}
		if c.Channels.Feishu.AppSecret != nil {
			channels.Feishu.AppSecret = *c.Channels.Feishu.AppSecret
		}
		if c.Channels.Feishu.EncryptKey != nil {
			channels.Feishu.EncryptKey = *c.Channels.Feishu.EncryptKey
		}
		if c.Channels.Feishu.VerificationToken != nil {
			channels.Feishu.VerificationToken = *c.Channels.Feishu.VerificationToken
		}
	}

	if c.Channels.QQ != nil && supportedChannels["qq"] {
		channels.QQ = QQConfig{
			Enabled:   true,
			AllowFrom: c.Channels.QQ.AllowFrom,
		}
		if c.Channels.QQ.AppID != nil {
			channels.QQ.AppID = *c.Channels.QQ.AppID
		}
		if c.Channels.QQ.AppSecret != nil {
			channels.QQ.AppSecret = *c.Channels.QQ.AppSecret
		}
	}

	if c.Channels.DingTalk != nil && supportedChannels["dingtalk"] {
		channels.DingTalk = DingTalkConfig{
			Enabled:   true,
			AllowFrom: c.Channels.DingTalk.AllowFrom,
		}
		if c.Channels.DingTalk.AppID != nil {
			channels.DingTalk.ClientID = *c.Channels.DingTalk.AppID
		}
		if c.Channels.DingTalk.AppSecret != nil {
			channels.DingTalk.ClientSecret = *c.Channels.DingTalk.AppSecret
		}
	}

	if c.Channels.MaixCam != nil && supportedChannels["maixcam"] {
		channels.MaixCam = MaixCamConfig{
			Enabled:   true,
			AllowFrom: c.Channels.MaixCam.AllowFrom,
		}
		if c.Channels.MaixCam.Host != nil {
			channels.MaixCam.Host = *c.Channels.MaixCam.Host
		}
		if c.Channels.MaixCam.Port != nil {
			channels.MaixCam.Port = *c.Channels.MaixCam.Port
		}
	}

	if c.Channels.Matrix != nil && supportedChannels["matrix"] {
		enabled := c.Channels.Matrix.Enabled == nil || *c.Channels.Matrix.Enabled
		channels.Matrix = MatrixConfig{
			Enabled:   enabled,
			AllowFrom: c.Channels.Matrix.AllowFrom,
		}
		if c.Channels.Matrix.Homeserver != nil {
			channels.Matrix.Homeserver = *c.Channels.Matrix.Homeserver
		}
		if c.Channels.Matrix.UserID != nil {
			channels.Matrix.UserID = *c.Channels.Matrix.UserID
		}
		if c.Channels.Matrix.AccessToken != nil {
			channels.Matrix.AccessToken = *c.Channels.Matrix.AccessToken
		}
	}

	if c.Channels.Signal != nil {
		*warnings = append(*warnings, "Channel 'signal': No GoGoClaw adapter available")
	}
	if c.Channels.IRC != nil {
		*warnings = append(*warnings, "Channel 'irc': No GoGoClaw adapter available")
	}
	if c.Channels.Mattermost != nil {
		*warnings = append(*warnings, "Channel 'mattermost': No GoGoClaw adapter available")
	}
	if c.Channels.IMessage != nil {
		*warnings = append(*warnings, "Channel 'imessage': No GoGoClaw adapter available")
	}
	if c.Channels.BlueBubbles != nil {
		*warnings = append(
			*warnings,
			"Channel 'bluebubbles': No GoGoClaw adapter available",
		)
	}

	return channels
}

func (c *OpenClawConfig) convertAgents(warnings *[]string) []AgentConfig {
	var agents []AgentConfig

	if c.Agents == nil {
		return agents
	}

	for _, entry := range c.Agents.List {
		agentID := entry.ID
		if agentID == "" {
			continue
		}

		agentName := agentID
		if entry.Name != nil {
			agentName = *entry.Name
		}

		agentCfg := AgentConfig{
			ID:      agentID,
			Name:    agentName,
			Default: len(agents) == 0,
		}

		if entry.Workspace != nil {
			agentCfg.Workspace = rewriteWorkspacePath(*entry.Workspace)
		}

		if entry.Model != nil {
			primary := entry.Model.GetPrimary()
			if primary != "" {
				agentCfg.Model = &AgentModelConfig{
					Primary:   primary,
					Fallbacks: entry.Model.GetFallbacks(),
				}
			}
		}

		if len(entry.Skills) > 0 {
			agentCfg.Skills = entry.Skills
		}

		agents = append(agents, agentCfg)
	}

	return agents
}

func (c *GoGoClawConfig) ToStandardConfig() *config.Config {
	cfg := config.DefaultConfig()

	cfg.Agents.Defaults.Workspace = c.Agents.Defaults.Workspace
	cfg.Agents.Defaults.Provider = c.Agents.Defaults.Provider
	cfg.Agents.Defaults.ModelName = c.Agents.Defaults.ModelName
	cfg.Agents.Defaults.ModelFallbacks = c.Agents.Defaults.ModelFallbacks

	for _, m := range c.ModelList {
		mc := &config.ModelConfig{
			ModelName: m.ModelName,
			Model:     m.Model,
			APIBase:   m.APIBase,
			Proxy:     m.Proxy,
		}
		if m.APIKey != "" {
			mc.SetAPIKey(m.APIKey)
		}
		cfg.ModelList = append(cfg.ModelList, mc)
	}

	cfg.Channels = c.Channels.ToStandardChannels()
	cfg.Gateway = c.Gateway.ToStandardGateway()
	cfg.Tools = c.Tools.ToStandardTools()

	cfg.Agents.List = make([]config.AgentConfig, len(c.Agents.List))
	for i, a := range c.Agents.List {
		cfg.Agents.List[i] = config.AgentConfig{
			ID:        a.ID,
			Default:   a.Default,
			Name:      a.Name,
			Workspace: a.Workspace,
			Skills:    a.Skills,
		}
		if a.Model != nil {
			cfg.Agents.List[i].Model = &config.AgentModelConfig{
				Primary:   a.Model.Primary,
				Fallbacks: a.Model.Fallbacks,
			}
		}
	}

	return cfg
}

func (c ChannelsConfig) ToStandardChannels() config.ChannelsConfig {
	channels := make(config.ChannelsConfig)

	setChannel(channels, "whatsapp", map[string]any{
		"enabled":    c.WhatsApp.Enabled,
		"bridge_url": c.WhatsApp.BridgeURL,
	})

	setChannel(channels, "telegram", func() map[string]any {
		m := map[string]any{
			"enabled": c.Telegram.Enabled,
			"proxy":   c.Telegram.Proxy,
		}
		if c.Telegram.Token != "" {
			m["token"] = config.NewSecureString(c.Telegram.Token)
		}
		return m
	}())

	setChannel(channels, "feishu", func() map[string]any {
		m := map[string]any{
			"enabled": c.Feishu.Enabled,
			"app_id":  c.Feishu.AppID,
		}
		if c.Feishu.AppSecret != "" {
			m["app_secret"] = config.NewSecureString(c.Feishu.AppSecret)
		}
		if c.Feishu.EncryptKey != "" {
			m["encrypt_key"] = config.NewSecureString(c.Feishu.EncryptKey)
		}
		if c.Feishu.VerificationToken != "" {
			m["verification_token"] = config.NewSecureString(c.Feishu.VerificationToken)
		}
		return m
	}())

	setChannel(channels, "discord", func() map[string]any {
		m := map[string]any{
			"enabled":      c.Discord.Enabled,
			"mention_only": c.Discord.MentionOnly,
		}
		if c.Discord.Token != "" {
			m["token"] = config.NewSecureString(c.Discord.Token)
		}
		return m
	}())

	setChannel(channels, "maixcam", map[string]any{
		"enabled": c.MaixCam.Enabled,
		"host":    c.MaixCam.Host,
		"port":    c.MaixCam.Port,
	})

	setChannel(channels, "qq", func() map[string]any {
		m := map[string]any{
			"enabled": c.QQ.Enabled,
			"app_id":  c.QQ.AppID,
		}
		if c.QQ.AppSecret != "" {
			m["app_secret"] = config.NewSecureString(c.QQ.AppSecret)
		}
		return m
	}())

	setChannel(channels, "dingtalk", func() map[string]any {
		m := map[string]any{
			"enabled":   c.DingTalk.Enabled,
			"client_id": c.DingTalk.ClientID,
		}
		if c.DingTalk.ClientSecret != "" {
			m["client_secret"] = config.NewSecureString(c.DingTalk.ClientSecret)
		}
		return m
	}())

	setChannel(channels, "slack", func() map[string]any {
		m := map[string]any{
			"enabled": c.Slack.Enabled,
		}
		if c.Slack.BotToken != "" {
			m["bot_token"] = config.NewSecureString(c.Slack.BotToken)
		}
		if c.Slack.AppToken != "" {
			m["app_token"] = config.NewSecureString(c.Slack.AppToken)
		}
		return m
	}())

	setChannel(channels, "matrix", func() map[string]any {
		m := map[string]any{
			"enabled":        c.Matrix.Enabled,
			"homeserver":     c.Matrix.Homeserver,
			"user_id":        c.Matrix.UserID,
			"allow_from":     c.Matrix.AllowFrom,
			"join_on_invite": true,
		}
		if c.Matrix.AccessToken != "" {
			m["access_token"] = config.NewSecureString(c.Matrix.AccessToken)
		}
		return m
	}())

	setChannel(channels, "line", func() map[string]any {
		m := map[string]any{
			"enabled":      c.LINE.Enabled,
			"webhook_host": c.LINE.WebhookHost,
			"webhook_port": c.LINE.WebhookPort,
			"webhook_path": c.LINE.WebhookPath,
		}
		if c.LINE.ChannelSecret != "" {
			m["channel_secret"] = config.NewSecureString(c.LINE.ChannelSecret)
		}
		if c.LINE.ChannelAccessToken != "" {
			m["channel_access_token"] = config.NewSecureString(c.LINE.ChannelAccessToken)
		}
		return m
	}())

	return channels
}

func setChannel(channels config.ChannelsConfig, name string, cfg any) {
	data, err := json.Marshal(cfg)
	if err != nil {
		return
	}
	// Wrap in "settings" for nested format
	var m map[string]any
	if err = json.Unmarshal(data, &m); err != nil {
		return
	}
	settings := make(map[string]any)
	for k, v := range m {
		if _, exists := config.BaseFieldNames[k]; !exists {
			settings[k] = v
			delete(m, k)
		}
	}
	if len(settings) > 0 {
		m["settings"] = settings
	}
	nestedData, err := json.Marshal(m)
	if err != nil {
		return
	}
	bc := &config.Channel{}
	if err := json.Unmarshal(nestedData, bc); err != nil {
		return
	}
	channels[name] = bc
}

func (c GatewayConfig) ToStandardGateway() config.GatewayConfig {
	return config.GatewayConfig{
		Host: c.Host,
		Port: c.Port,
	}
}

func (c ToolsConfig) ToStandardTools() config.ToolsConfig {
	brave := config.BraveConfig{
		Enabled:    c.Web.Brave.Enabled,
		MaxResults: c.Web.Brave.MaxResults,
	}
	if c.Web.Brave.APIKey != "" {
		brave.SetAPIKey(c.Web.Brave.APIKey)
	}
	if len(c.Web.Brave.APIKeys) > 0 {
		brave.SetAPIKeys(c.Web.Brave.APIKeys)
	}

	tavily := config.TavilyConfig{
		Enabled:    c.Web.Tavily.Enabled,
		BaseURL:    c.Web.Tavily.BaseURL,
		MaxResults: c.Web.Tavily.MaxResults,
	}
	if c.Web.Tavily.APIKey != "" {
		tavily.SetAPIKey(c.Web.Tavily.APIKey)
	}

	perplexity := config.PerplexityConfig{
		Enabled:    c.Web.Perplexity.Enabled,
		MaxResults: c.Web.Perplexity.MaxResults,
	}
	if c.Web.Perplexity.APIKey != "" {
		perplexity.SetAPIKey(c.Web.Perplexity.APIKey)
	}

	return config.ToolsConfig{
		Web: config.WebToolsConfig{
			Brave:  brave,
			Tavily: tavily,
			DuckDuckGo: config.DuckDuckGoConfig{
				Enabled:    c.Web.DuckDuckGo.Enabled,
				MaxResults: c.Web.DuckDuckGo.MaxResults,
			},
			Perplexity: perplexity,
			Proxy:      c.Web.Proxy,
		},
		Cron: config.CronToolsConfig{
			ExecTimeoutMinutes: c.Cron.ExecTimeoutMinutes,
		},
		Exec: config.ExecConfig{
			EnableDenyPatterns: c.Exec.EnableDenyPatterns,
			CustomDenyPatterns: c.Exec.CustomDenyPatterns,
			AllowRemote:        config.DefaultConfig().Tools.Exec.AllowRemote,
		},
	}
}
