package credential

import "strings"

// FilterChildEnv returns env without the credential passphrase variable.
// Subprocesses spawned for tools, hooks, and MCP servers must not inherit
// the passphrase used to decrypt credentials at rest.
func FilterChildEnv(env []string) []string {
	prefix := PassphraseEnvVar + "="
	out := make([]string, 0, len(env))
	for _, item := range env {
		if strings.HasPrefix(item, prefix) {
			continue
		}
		out = append(out, item)
	}
	return out
}
