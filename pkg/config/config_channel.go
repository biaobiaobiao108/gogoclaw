package config

import (
	"encoding/json"
	"strings"

	"gopkg.in/yaml.v3"
)

// Channel type constants — single source of truth for all channel type names.
const (
	ChannelPico       = "pico"
	ChannelPicoClient = "pico_client"
	ChannelTelegram   = "telegram"
	ChannelDiscord    = "discord"
	ChannelFeishu     = "feishu"
	ChannelWeixin     = "weixin"
	ChannelQQ         = "qq"
)

func initChannel() {
	registerSingletonChannel(ChannelPico)
	registerSingletonChannel(ChannelPicoClient)
}

// singletonRegistry stores which channel types are singletons (only allow one instance).
// Each channel type should call registerSingletonChannel in its init() if it's a singleton.
var singletonRegistry = make(map[string]struct{})

// registerSingletonChannel marks a channel type as singleton (only one instance allowed).
// Should be called from the channel type's init() function.
func registerSingletonChannel(channelType string) {
	singletonRegistry[channelType] = struct{}{}
}

// IsSingletonChannel returns true if the channel type only allows one instance.
func IsSingletonChannel(channelType string) bool {
	_, ok := singletonRegistry[channelType]
	return ok
}

// RawNode stores raw configuration data as JSON bytes, supporting both JSON and YAML.
// Internally uses json.RawMessage, so Decode always uses json.Unmarshal
// which correctly respects json struct tags.
type RawNode json.RawMessage

// UnmarshalJSON implements json.Unmarshaler: stores raw JSON bytes.
// NOTE: yaml.Unmarshal may call this when unmarshaling into RawNode fields.
// We detect if the input looks like YAML (not JSON) and handle it.
func (r *RawNode) UnmarshalJSON(data []byte) error {
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "null" || trimmed == "{}" || trimmed == "[]" {
		*r = nil
		return nil
	}

	// If it doesn't look like JSON (starts with {, [, ", digit, n, t, f),
	// it's probably YAML data passed through yaml.Unmarshal.
	// Try to parse as YAML and convert to JSON.
	if len(trimmed) > 0 {
		first := trimmed[0]
		if first != '{' && first != '[' && first != '"' && first != '-' &&
			!(first >= '0' && first <= '9') && first != 'n' && first != 't' && first != 'f' {
			// Looks like YAML, not JSON. Parse as YAML and convert to JSON.
			var v any
			if err := yaml.Unmarshal(data, &v); err != nil {
				return err
			}
			jsonData, err := json.Marshal(v)
			if err != nil {
				return err
			}
			*r = jsonData
			return nil
		}
	}

	*r = append((*r)[:0:0], data...)
	return nil
}

// MarshalJSON implements json.Marshaler: outputs stored JSON bytes.
func (r RawNode) MarshalJSON() ([]byte, error) {
	if len(r) == 0 {
		return []byte("null"), nil
	}
	return r, nil
}

// UnmarshalYAML implements yaml.Unmarshaler: converts YAML node to JSON bytes.
// Merges the incoming YAML values with existing data, with YAML taking precedence.
func (r *RawNode) UnmarshalYAML(value *yaml.Node) error {
	if value.Kind == 0 {
		//*r = nil
		return nil
	}
	var v1, v2 map[string]any
	if len(*r) > 0 {
		if err := json.Unmarshal(*r, &v1); err != nil {
			return err
		}
	}
	if err := value.Decode(&v2); err != nil {
		return err
	}
	v := mergeMap(v1, v2)
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	*r = data
	return nil
}

// mergeMap deeply merges two map[string]any.
// dst: base map
// src: override map (same keys overwrite dst, nested maps are merged recursively)
// Returns a new map without modifying the originals.
func mergeMap(dst, src map[string]any) map[string]any {
	result := make(map[string]any)

	for k, v := range dst {
		result[k] = v
	}

	for k, srcVal := range src {
		dstVal, exists := result[k]

		if !exists {
			result[k] = srcVal
			continue
		}

		dstMap, dstIsMap := toMap(dstVal)
		srcMap, srcIsMap := toMap(srcVal)

		if dstIsMap && srcIsMap {
			result[k] = mergeMap(dstMap, srcMap)
		} else {
			result[k] = srcVal
		}
	}

	return result
}

// toMap safely converts any value to map[string]any.
func toMap(v any) (map[string]any, bool) {
	m, ok := v.(map[string]any)
	return m, ok
}

// MarshalYAML implements yaml.ValueMarshaler: converts stored JSON back to a YAML-compatible value.
func (r RawNode) MarshalYAML() (any, error) {
	if len(r) == 0 {
		return nil, nil
	}
	var v any
	if err := json.Unmarshal(r, &v); err != nil {
		return nil, err
	}
	return v, nil
}

// Decode unmarshals the stored data into the given target struct using json.Unmarshal.
func (r *RawNode) Decode(target any) error {
	if len(*r) == 0 {
		return nil
	}
	return json.Unmarshal(*r, target)
}

// IsEmpty returns true if the node has not been populated.
func (r *RawNode) IsEmpty() bool {
	return len(*r) == 0
}
