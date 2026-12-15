package credential

import (
	"slices"
	"testing"
)

func TestFilterChildEnvRemovesPassphrase(t *testing.T) {
	env := []string{
		"PATH=/usr/bin",
		PassphraseEnvVar + "=secret",
		"GOGOCLAW_KEY_PASSPHRASE_EXTRA=keep",
		"HOME=/home/user",
	}
	got := FilterChildEnv(env)
	want := []string{"PATH=/usr/bin", "GOGOCLAW_KEY_PASSPHRASE_EXTRA=keep", "HOME=/home/user"}
	if !slices.Equal(got, want) {
		t.Fatalf("FilterChildEnv = %v, want %v", got, want)
	}
}
