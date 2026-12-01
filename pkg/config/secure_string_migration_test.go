package config

import (
	"testing"

	"github.com/biaobiaobiao108/gogoclaw/pkg/credential"
)

func TestSecureStringMarshalYAMLUpgradesLegacyEncryption(t *testing.T) {
	mustSetupSSHKey(t)
	const passphrase = "migration-test-passphrase"
	originalProvider := credential.PassphraseProvider
	credential.PassphraseProvider = func() string { return passphrase }
	t.Cleanup(func() { credential.PassphraseProvider = originalProvider })

	value := SecureString{raw: "enc://legacy-v1-value", resolved: "sk-migrated-secret"}
	marshaled, err := value.MarshalYAML()
	if err != nil {
		t.Fatalf("MarshalYAML: %v", err)
	}
	encrypted, ok := marshaled.(string)
	if !ok {
		t.Fatalf("marshaled type = %T, want string", marshaled)
	}
	if !credential.IsCurrentEncryption(encrypted) {
		t.Fatalf("migrated value = %q, want current encrypted format", encrypted)
	}

	resolved, err := credential.NewResolver(t.TempDir()).Resolve(encrypted)
	if err != nil {
		t.Fatalf("Resolve migrated value: %v", err)
	}
	if resolved != "sk-migrated-secret" {
		t.Fatalf("resolved = %q, want %q", resolved, "sk-migrated-secret")
	}
}
