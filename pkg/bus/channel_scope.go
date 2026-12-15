package bus

import "strings"

// IsExternalMessagingChannel reports whether messages on channel are delivered
// to people outside GoGoClaw. Pico is the authenticated Web transport and is
// not an external messaging channel.
func IsExternalMessagingChannel(channel string) bool {
	channel = strings.ToLower(strings.TrimSpace(channel))
	if channel == "" || channel == "pico" || channel == "delegation" || channel == "system" || channel == "cli" {
		return false
	}
	return !strings.HasPrefix(channel, "internal-") && !strings.HasPrefix(channel, "evolution-")
}
