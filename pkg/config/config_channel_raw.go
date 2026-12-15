package config

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/biaobiaobiao108/gogoclaw/pkg/logger"
)

// Channel defines the common fields shared by all channel types.
// Channel-specific settings go into Settings (nested format only).
// The settings struct should use SecureString/SecureStrings for sensitive fields.
//
// Decode stores the settings pointer internally; subsequent modifications to the
// decoded struct are automatically reflected in MarshalJSON/MarshalYAML.
//
// MarshalJSON outputs nested format (common fields at top level, settings as sub-key).
// MarshalYAML outputs only secure fields (for .security.yml).
//
// Standard Go JSON/YAML unmarshaling handles nested format correctly:
//   - JSON: {"enabled": true, "type": "telegram", "settings": {"base_url": "..."}}
//   - YAML: settings: {token: xxx}  (for .security.yml)
type Channel struct {
	name               string
	Enabled            bool                `json:"enabled"                 yaml:"-"`
	Type               string              `json:"type"                    yaml:"-"`
	InternalBots       FlexibleStringSlice `json:"internal_bots,omitempty"  yaml:"-"`
	AllowedTools       FlexibleStringSlice `json:"allowed_tools,omitempty"  yaml:"-"`
	AllowedProjects    FlexibleStringSlice `json:"allowed_projects,omitempty" yaml:"-"`
	AllowFrom          FlexibleStringSlice `json:"allow_from,omitempty"    yaml:"-"`
	ReasoningChannelID string              `json:"reasoning_channel_id"    yaml:"-"`
	GroupTrigger       GroupTriggerConfig  `json:"group_trigger,omitempty" yaml:"-"`
	Typing             TypingConfig        `json:"typing,omitempty"        yaml:"-"`
	Placeholder        PlaceholderConfig   `json:"placeholder,omitempty"   yaml:"-"`
	Settings           RawNode             `json:"settings,omitzero"       yaml:"settings,omitempty"`
	extend             any
}

// AllowsInternalBot reports whether an external request on this channel may
// hand work to botID. The main bot always remains available to itself.
func (b Channel) AllowsInternalBot(botID, mainBotID string) bool {
	botID = strings.ToLower(strings.TrimSpace(botID))
	if botID == "" || botID == strings.ToLower(strings.TrimSpace(mainBotID)) {
		return true
	}
	for _, allowed := range b.InternalBots {
		if strings.ToLower(strings.TrimSpace(allowed)) == botID {
			return true
		}
	}
	return false
}

// MarshalJSON implements json.Marshaler for Channel.
// Outputs nested format: common fields at top level, channel-specific in "settings".
// Secure fields (SecureString/SecureStrings) are removed from settings output.
func (b Channel) MarshalJSON() ([]byte, error) {
	var settings RawNode
	if b.extend != nil {
		raw, err := json.Marshal(b.extend)
		if err != nil {
			return nil, err
		}
		raw = preserveExplicitDisabledStreaming(raw, b.Settings)
		settings = raw
	} else {
		settings = b.Settings
	}

	out := b
	out.Settings = settings

	// Use type alias to bypass our custom MarshalJSON (infinite recursion)
	type Alias Channel
	return json.Marshal((*Alias)(&out))
}

func preserveExplicitDisabledStreaming(settings, original RawNode) RawNode {
	if len(original) == 0 || len(settings) == 0 {
		return settings
	}

	var originalMap map[string]any
	if err := json.Unmarshal(original, &originalMap); err != nil {
		return settings
	}
	originalStreaming, ok := originalMap["streaming"].(map[string]any)
	if !ok || originalStreaming["enabled"] != false {
		return settings
	}

	var settingsMap map[string]any
	if err := json.Unmarshal(settings, &settingsMap); err != nil {
		return settings
	}
	if _, exists := settingsMap["streaming"]; exists {
		return settings
	}
	settingsMap["streaming"] = map[string]any{"enabled": false}

	data, err := json.Marshal(settingsMap)
	if err != nil {
		return settings
	}
	return data
}

// MarshalYAML implements yaml.ValueMarshaler for Channel.
// Outputs only secure fields in the Settings YAML (for .security.yml).
// If Decode was called, it serializes from the stored extend (reflecting any
// modifications); otherwise falls back to decoding Settings via the channel Type
// to extract secure fields.
func (b Channel) MarshalYAML() (any, error) {
	decoded, _ := b.GetDecoded()
	return struct {
		Settings any `json:"settings,omitzero" yaml:"settings,omitempty"`
	}{
		Settings: decoded,
	}, nil
}

// Name returns the channel name.
func (b *Channel) Name() string {
	return b.name
}

// SetName sets the channel name.
func (b *Channel) SetName(name string) {
	b.name = name
}

// SetSecretField sets a secure field value by field name in the Settings JSON.
// NOTE: This only operates on raw Settings. If Decode() has been called,
// prefer modifying the typed struct directly — MarshalJSON serializes from extend.
func (b *Channel) SetSecretField(fieldName string, value SecureString) {
	var m map[string]any
	if err := json.Unmarshal(b.Settings, &m); err != nil {
		return
	}
	m[fieldName] = value
	data, err := json.Marshal(m)
	if err != nil {
		return
	}
	b.Settings = data
}

// Decode decodes the Settings node into the given target struct and stores
// the pointer internally. Subsequent modifications to the target are
// automatically reflected in MarshalJSON/MarshalYAML (no explicit Encode needed).
func (b *Channel) Decode(target any) error {
	if target == nil {
		return fmt.Errorf("target is nil")
	}
	if err := b.Settings.Decode(target); err != nil {
		return err
	}
	b.extend = target
	return nil
}

// GetDecoded returns the previously decoded settings struct.
// If Decode hasn't been called yet, it lazily decodes using the channel Type prototype.
// Returns an error if decoding fails; the decoded value (possibly nil) is still returned
// so callers can distinguish between "not decoded" and "decode failed".
func (b *Channel) GetDecoded() (any, error) {
	if b.extend == nil {
		// fallback to prototype-based creation
		if target := newChannelSettings(b.Type); target != nil {
			if err := b.Decode(target); err != nil {
				return nil, fmt.Errorf("channel %q failed to decode settings: %w", b.name, err)
			}
		}
	}
	return b.extend, nil
}

// UnmarshalYAML implements yaml.Unmarshaler for Channel.
// Merges the YAML node into the existing Channel.
// Supports both nested format (settings: {...}) and flat format (token: xxx).
func (b *Channel) UnmarshalYAML(value *yaml.Node) error {
	if value.Kind == 0 {
		return nil
	}

	type alias Channel
	a := alias(*b)
	err := value.Decode(&a)
	if err != nil {
		logger.Errorf("decode yaml error: %v", err)
		return err
	}

	*b = *(*Channel)(&a)

	if len(b.Settings) > 0 {
		b.extend = nil
	}

	// Channel settings were historically written directly under the channel
	// name in .security.yml (for example, `discord: {token: ...}`). Keep that
	// format readable while the canonical config and current writer use the
	// nested `settings` object.
	if value.Kind != yaml.MappingNode {
		return nil
	}
	flatSettings := make(map[string]any)
	hasNestedSettings := false
	for i := 0; i+1 < len(value.Content); i += 2 {
		key := value.Content[i].Value
		if key == "settings" {
			hasNestedSettings = true
			continue
		}
		if key == "name" {
			continue
		}
		if _, isBaseField := BaseFieldNames[key]; isBaseField {
			continue
		}

		var setting any
		if err := value.Content[i+1].Decode(&setting); err != nil {
			return fmt.Errorf("decode flat channel setting %q: %w", key, err)
		}
		flatSettings[key] = setting
	}
	if hasNestedSettings || len(flatSettings) == 0 {
		return nil
	}

	settings := make(map[string]any)
	if len(b.Settings) > 0 {
		if err := json.Unmarshal(b.Settings, &settings); err != nil {
			return fmt.Errorf("decode existing channel settings: %w", err)
		}
	}
	for key, setting := range flatSettings {
		settings[key] = setting
	}
	settingsJSON, err := json.Marshal(settings)
	if err != nil {
		return fmt.Errorf("encode flat channel settings: %w", err)
	}
	b.Settings = RawNode(settingsJSON)
	b.extend = nil

	return nil
}

// SettingsIsEmpty returns true if Settings has not been populated.
func (b *Channel) SettingsIsEmpty() bool {
	return b.Settings.IsEmpty()
}

// CollectSensitiveValues returns all sensitive string values from this Channel's
// decoded settings (extend). Used by the security filter system.
func (b Channel) CollectSensitiveValues() []string {
	if b.extend == nil {
		return nil
	}
	var values []string
	collectSensitive(reflect.ValueOf(b.extend), &values)
	return values
}
