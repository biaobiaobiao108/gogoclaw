# Credential Encryption

GoGoClaw supports encrypting `api_key`/`api_keys` values in `model_list` configuration entries.
New encrypted values use `enc://v2:<base64>` and are decrypted automatically when loaded.

---

## Quick Start

**1. Set your passphrase**

```bash
export GOGOCLAW_KEY_PASSPHRASE="your-passphrase"
```

**2. Encrypt an API key**

Run `gogoclaw onboard` — it prompts for your passphrase and generates the SSH key,
then automatically re-encrypts any plaintext `api_key` entries in your config on
the next `SaveConfig` call. The resulting value will look like:

```
enc://v2:AAAA...base64...
```

**3. Paste the output into your config**

```json
{
  "model_list": [
    {
      "model_name": "gpt-4o",
      "model": "openai/gpt-4o",
      "api_keys": ["enc://v2:AAAA...base64..."],
      "api_base": "https://api.openai.com/v1"
    }
  ]
}
```

---

## Supported `api_key` Formats

The same formats apply to both `api_key` (singular) and individual elements in the `api_keys` (array) field:

| Format | Example | Behaviour |
|--------|---------|-----------|
| Plaintext | `sk-abc123` | Used as-is |
| File reference | `file://openai.key` | Content read from the same directory as the config file |
| Encrypted | `enc://v2:<base64>` | Current Argon2id format, decrypted using `GOGOCLAW_KEY_PASSPHRASE` and the SSH key |
| Legacy encrypted | `enc://<base64>` | Read-only HKDF compatibility; rewritten as v2 on the next save when the passphrase is available |
| Empty | `""` | Passed through unchanged |

---

## Cryptographic Design

### Key Derivation

New values use **Argon2id**, with both the passphrase and an SSH private key as required inputs.

```
sshHash = SHA256(ssh_private_key_file_bytes)
passwordSecret = HMAC-SHA256(key=sshHash, message=passphrase)
argonSalt      = SHA256("gogoclaw-credential-v2-salt" || salt || sshHash)
aes_key        = Argon2id(passwordSecret, argonSalt, time=3, memory=64 MiB, threads=2, 32 bytes)
```

`time=3` means three passes over the configured 64 MiB memory block.

Legacy values use `HKDF-SHA256(HMAC-SHA256(sshHash, passphrase), salt, info="gogoclaw-credential-v1")`. That path is kept only for decryption compatibility.

### Encryption

```
AES-256-GCM(key=aes_key, nonce=random[12], plaintext=api_key)
```

### Wire Format

```
enc://v2:<base64( salt[16] + nonce[12] + ciphertext )>
```

| Field | Size | Description |
|-------|------|-------------|
| `salt` | 16 bytes | Random per encryption; expanded into the Argon2id salt with the SSH key hash |
| `nonce` | 12 bytes | Random per encryption; AES-GCM IV |
| `ciphertext` | variable | AES-256-GCM ciphertext + 16-byte authentication tag |

The GCM authentication tag is appended to the ciphertext automatically. Any tampering causes decryption to fail with an error rather than returning corrupt plaintext.

### Performance

Argon2id intentionally uses 64 MiB of memory per derivation with three passes and two lanes. The actual cost depends on the CPU and memory bandwidth of the deployment device and should be measured there. Each encrypted value resolved at startup incurs this work; GoGoClaw does not claim a fixed millisecond result.

---

## SSH Key and Passphrase

When a SSH private key is provided, breaking the encryption requires **both**:

1. The **passphrase** (`GOGOCLAW_KEY_PASSPHRASE`)
2. The **SSH private key file**

This means a leaked config file alone is not sufficient to recover the API key. It does **not** make a weak passphrase safe: if both the configuration and SSH private key are exposed, an attacker can perform an offline passphrase-guessing attack against Argon2id. Use a long, unique passphrase that is independent of the SSH key.

### Threat Model

| Attacker Has | Can Decrypt? |
|---|---|
| Config file only | No — needs passphrase + SSH key |
| SSH key only | No — needs passphrase |
| Passphrase only | No — needs SSH key |
| Config file + SSH key, without passphrase | Not directly, but the passphrase can be guessed offline; its strength is the remaining boundary |
| Config file + SSH key + passphrase | Yes — full compromise |

---

## Environment Variables

| Variable | Required | Description |
|----------|----------|-------------|
| `GOGOCLAW_KEY_PASSPHRASE` | Yes (for `enc://`) | Passphrase used for key derivation |
| `GOGOCLAW_SSH_KEY_PATH` | No | Path to SSH private key. If not set, auto-detects from `~/.ssh/gogoclaw_ed25519.key` |

### SSH Key Auto-Detection

If `GOGOCLAW_SSH_KEY_PATH` is not set, GoGoClaw looks for the gogoclaw-specific key:

```
~/.ssh/gogoclaw_ed25519.key
```

This dedicated file avoids conflicts with the user's existing SSH keys.
Run `gogoclaw onboard` to generate it automatically.

`os.UserHomeDir()` is used for cross-platform home directory resolution (reads `USERPROFILE` on Windows, `HOME` on Unix/macOS).

> **Note:** An SSH key file is required for credential encryption. If no key is found and `GOGOCLAW_SSH_KEY_PATH` is not set, encryption/decryption will fail. Run `gogoclaw onboard` to generate the key automatically.

---

## Migration

Because the required secret material is `GOGOCLAW_KEY_PASSPHRASE` and the SSH private key file, migration is straightforward:

1. Copy the config file to the new machine.
2. Set `GOGOCLAW_KEY_PASSPHRASE` to the same value.
3. Copy the SSH private key file to the same path (or set `GOGOCLAW_SSH_KEY_PATH` to its new location).

Legacy `enc://` values remain readable after migration. The next configuration save with the passphrase available rewrites them in the current `enc://v2:` format; no manual re-encryption step is required.

---

## Security Considerations

- **Both passphrase and SSH key are required.** Losing either input prevents decryption. Run `gogoclaw onboard` to generate the SSH key if it does not exist.
- **The passphrase remains a security boundary.** If the config and SSH key leak together, use of a high-entropy, independent passphrase is what makes offline guessing impractical.
- **The SSH key is read-only at runtime.** GoGoClaw never writes to or modifies the SSH key file.
- **Plaintext keys remain supported.** Existing configs without `enc://` are unaffected.
- **The wire format is explicitly versioned.** Current values carry the `enc://v2:` prefix; unversioned `enc://` values are the legacy read-compatible format.
