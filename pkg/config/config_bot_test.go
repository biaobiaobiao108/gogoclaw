package config

import "testing"

func TestValidBotIDAndAvatar(t *testing.T) {
	for _, id := range []string{"main", "researcher", "support-2", "ops_bot"} {
		if !ValidBotID(id) {
			t.Errorf("ValidBotID(%q) = false", id)
		}
	}
	for _, id := range []string{"", "Uppercase", "with space", "-leading", "a/b", "012345678901234567890123456789012"} {
		if ValidBotID(id) {
			t.Errorf("ValidBotID(%q) = true", id)
		}
	}
	if !ValidBotAvatar("") || !ValidBotAvatar("orbit") {
		t.Fatal("known avatar rejected")
	}
	if ValidBotAvatar("remote-url") {
		t.Fatal("unknown avatar accepted")
	}
}

func TestValidateMainBotRejectsArchivedMain(t *testing.T) {
	cfg := AgentsConfig{
		MainBot: "main",
		List: []AgentConfig{
			{ID: "main", Default: true, Archived: true},
			{ID: "support"},
		},
	}
	if err := cfg.ValidateMainBot(); err == nil {
		t.Fatal("archived main bot was accepted")
	}
}
