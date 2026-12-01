package credential

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func encryptLegacyForTest(t *testing.T, passphrase, sshKeyPath, plaintext string) string {
	t.Helper()

	salt := make([]byte, saltLen)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		t.Fatal(err)
	}
	key, err := deriveLegacyKey(passphrase, sshKeyPath, salt)
	if err != nil {
		t.Fatal(err)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		t.Fatal(err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		t.Fatal(err)
	}
	nonce := make([]byte, nonceLen)
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		t.Fatal(err)
	}
	ciphertext := gcm.Seal(nil, nonce, []byte(plaintext), nil)
	blob := append(append(append([]byte{}, salt...), nonce...), ciphertext...)
	return EncScheme + base64.StdEncoding.EncodeToString(blob)
}

func TestResolveEncrypted_LegacyV1Compatibility(t *testing.T) {
	dir := t.TempDir()
	sshKeyPath := filepath.Join(dir, "gogoclaw_ed25519.key")
	if err := os.WriteFile(sshKeyPath, []byte("legacy-test-key-material\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	const passphrase = "legacy-test-passphrase"
	const plaintext = "sk-legacy-secret"
	t.Setenv(SSHKeyPathEnvVar, sshKeyPath)

	legacy := encryptLegacyForTest(t, passphrase, sshKeyPath, plaintext)
	originalProvider := PassphraseProvider
	PassphraseProvider = func() string { return passphrase }
	t.Cleanup(func() { PassphraseProvider = originalProvider })

	r := NewResolver(dir)
	got, err := r.Resolve(legacy)
	if err != nil {
		t.Fatalf("Resolve legacy value: %v", err)
	}
	if got != plaintext {
		t.Fatalf("got %q, want %q", got, plaintext)
	}
}
