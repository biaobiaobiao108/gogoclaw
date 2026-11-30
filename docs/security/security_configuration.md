# Security Configuration

## Overview

GoGoClaw supports separating sensitive data (API keys, tokens, secrets, passwords) from the main configuration by storing them in a `.security.yml` file. This improves security by:

1. **Separation of concerns**: Configuration settings and secrets are in separate files
2. **Easier sharing**: The main config can be shared without exposing sensitive data
3. **Better version control**: `.security.yml` should be added to `.gitignore`
4. **Flexible deployment**: Different environments can use different security files

## File Structure

```
~/.gogoclaw/
├── config.json          # Main configuration (safe to share)
└── .security.yml         # Security data (never share)
```

## How It Works

The security configuration works through **direct field mapping**, NOT through `ref:` string references. The system automatically loads values from `.security.yml` and applies them to the corresponding fields in `config.json`.

### Key Points:

- Values in `.security.yml` are automatically mapped to corresponding fields in the config
- The mapping is based on field names and structure, not on reference strings
- If a value exists in `.security.yml`, it **overrides** the value in `config.json`
- You can omit sensitive fields from `config.json` entirely (recommended)

## Security Configuration Structure

### Complete Example: .security.yml

```yaml
# Model API Keys
# All models MUST use `api_keys` (plural) array format
# Even a single key must be provided as an array with one element
model_list:
  gpt-5.4:
    api_keys:
      - "sk-proj-your-actual-openai-key-1"
      - "sk-proj-your-actual-openai-key-2"  # Optional: Multiple keys for failover
  claude-sonnet-4.6:
    api_keys:
      - "sk-ant-your-actual-anthropic-key"  # Single key in array format

# Channel Tokens
channel_list:
  telegram:
    settings:
      token: "your-telegram-bot-token"
  feishu:
    settings:
      app_secret: "your-feishu-app-secret"
      encrypt_key: "your-feishu-encrypt-key"
      verification_token: "your-feishu-verification-token"
  discord:
    settings:
      token: "your-discord-bot-token"
  weixin:
    settings:
      token: "your-weixin-token"
  qq:
    settings:
      app_secret: "your-qq-app-secret"
  pico:
    settings:
      token: "your-pico-token"

# Web Tool API Keys
web:
  brave:
    api_keys:
      - "BSAyour-brave-api-key-1"
      - "BSAyour-brave-api-key-2"  # Optional: Multiple keys for failover
  tavily:
    api_keys:
      - "tvly-your-tavily-api-key"  # Single key in array format
  perplexity:
    api_keys:
      - "pplx-your-perplexity-api-key"  # Single key in array format
  glm_search:
    api_key: "your-glm-search-api-key"  # GLMSearch uses single key format (not array)
  baidu_search:
    api_key: "your-baidu-search-api-key"

# Skills Registry Tokens
skills:
  github:
    token: "your-github-token"
  clawhub:
    auth_token: "your-clawhub-auth-token"
```

## Usage

### Step 1: Create .security.yml

Create or copy the security file:
```bash
cp security.example.yml ~/.gogoclaw/.security.yml
```

### Step 2: Fill in your actual values

Edit `~/.gogoclaw/.security.yml` and replace placeholder values with your actual API keys and tokens.

### Step 3: Set proper permissions

```bash
chmod 600 ~/.gogoclaw/.security.yml
```

### Step 4: Simplify config.json (Recommended)

You can now remove sensitive fields from `config.json` since they're loaded from `.security.yml`:

**Before:**
```json
{
  "model_list": [
    {
      "model_name": "gpt-5.4",
      "model": "openai/gpt-5.4",
      "api_base": "https://api.openai.com/v1",
      "api_keys": ["sk-your-actual-api-key-here"]
    }
  ],
  "channel_list": {
    "telegram": {
      "enabled": true,
      "type": "telegram",
      "token": "1234567890:ABCdefGHIjklMNOpqrsTUVwxyz"
    }
  }
}
```

**After:**
```json
{
  "model_list": [
    {
      "model_name": "gpt-5.4",
      "model": "openai/gpt-5.4",
      "api_base": "https://api.openai.com/v1"
      // api_key is now loaded from .security.yml
    }
  ],
  "channel_list": {
    "telegram": {
      "enabled": true,
      "type": "telegram"
      // token is now loaded from .security.yml
    }
  }
}
```

### Step 5: Verify

Restart GoGoClaw and verify it loads correctly:
```bash
gogoclaw --version
```

## Field Mapping Rules

### Models

**In .security.yml:**
```yaml
model_list:
  <model_name>:
    api_keys:
      - "key-1"
      - "key-2"
```

**Mapping:**
- Field `api_keys` (array) maps to the model's API keys
- The `<model_name>` must match the `model_name` field in `config.json`
- Supports indexed names (e.g., "gpt-5.4:0") - the system will also try the base name ("gpt-5.4")

### Channels

Channel secrets use the same names in `.security.yml` and `config.json`:

**In .security.yml:**
```yaml
channel_list:
  telegram:
    settings:
      token: "value"
  feishu:
    settings:
      app_secret: "value"
      encrypt_key: "value"
      verification_token: "value"
  discord:
    settings:
      token: "value"
```

**Mapping:**
- `channel_list.telegram.settings.token` → `config.channel_list.telegram.settings.token`
- `channel_list.feishu.settings.app_secret` → `config.channel_list.feishu.settings.app_secret`
- etc.

### Web Tools

**Brave, Tavily, Perplexity, Kagi:**
```yaml
web:
  brave:
    api_keys:
      - "key-1"
      - "key-2"
  kagi:
    api_keys:
      - "your-kagi-api-key"
```
- Use `api_keys` (plural) array format

**GLMSearch:**
```yaml
web:
  glm_search:
    api_key: "single-key-here"
```
- Use `api_key` (singular) single string format

**BaiduSearch:**
```yaml
web:
  baidu_search:
    api_key: "your-key"
```
- Use `api_key` (singular) single string format

### Skills

**In .security.yml:**
```yaml
skills:
  github:
    token: "value"
  clawhub:
    auth_token: "value"
```

## API Key Formats

### Models - Single key

Use array format with one element:
```yaml
model_list:
  gpt-5.4:
    api_keys:
      - "sk-your-key"
```

### Models - Multiple keys (Load Balancing & Failover)

Use array format with multiple elements:
```yaml
model_list:
  gpt-5.4:
    api_keys:
      - "sk-your-key-1"
      - "sk-your-key-2"
      - "sk-your-key-3"
```

**Benefits:**
- **Load balancing**: Requests are distributed across multiple keys
- **Failover**: Automatic switching to another key if one fails
- **Rate limit management**: Distribute usage across multiple keys
- **High availability**: Reduce downtime during API provider issues

### Web Tools (Brave/Tavily/Perplexity/Kagi) - Single key

```yaml
web:
  brave:
    api_keys:
      - "BSA-your-key"
  kagi:
    api_keys:
      - "your-kagi-api-key"
```

### Web Tools (Brave/Tavily/Perplexity/Kagi) - Multiple keys

```yaml
web:
  brave:
    api_keys:
      - "BSA-key-1"
      - "BSA-key-2"
  kagi:
    api_keys:
      - "kagi-key-1"
      - "kagi-key-2"
```

### Web Tool (GLMSearch/BaiduSearch) - Single key only

```yaml
web:
  glm_search:
    api_key: "your-glm-key"  # Single string (NOT array)
  baidu_search:
    api_key: "your-baidu-key"  # Single string (NOT array)
```

## Model Name Matching

The system supports intelligent model name matching in `.security.yml`:

### Example 1: Exact Match

**config.json:**
```json
{
  "model_name": "gpt-5.4:0"
}
```

**.security.yml (exact match with index):**
```yaml
model_list:
  gpt-5.4:0:
    api_keys: ["key-1"]
```

### Example 2: Base Name Match

**config.json:**
```json
{
  "model_name": "gpt-5.4:0"
}
```

**.security.yml (base name without index):**
```yaml
model_list:
  gpt-5.4:
    api_keys: ["key-1", "key-2"]
```

Both methods work. The base name match allows you to use simpler keys in `.security.yml` even when your config uses indexed model names for load balancing.

## Backward Compatibility

The system maintains full backward compatibility:

1. **Direct values**: You can still use direct values in `config.json` (not recommended for production)
2. **Mixed usage**: You can have some fields in `.security.yml` and others in `config.json`
3. **Optional security file**: If `.security.yml` doesn't exist, the system will only use values from `config.json`
4. **Override behavior**: If a field exists in both files, `.security.yml` value takes precedence

## Environment Variables

You can override channel and tool security values using environment variables:

**For channels:**
```bash
export GOGOCLAW_CHANNELS_TELEGRAM_TOKEN="token-from-env"
export GOGOCLAW_CHANNELS_FEISHU_APP_SECRET="secret-from-env"
```

**For web tools:**
```bash
export GOGOCLAW_TOOLS_WEB_BRAVE_API_KEY="key-from-env"
export GOGOCLAW_TOOLS_WEB_BAIDU_API_KEY="baidu-key-from-env"
```

Environment variables have the highest priority and will override both `config.json` and `.security.yml` values.

The pattern is: `GOGOCLAW_<SECTION>_<KEY>_<FIELD>` with underscores separating path segments and converted to uppercase.

## Public Exposure Mode

GoGoClaw treats the following deployments as publicly exposed:

- the launcher listens on a non-loopback address;
- an external access public URL is configured;
- a standalone gateway listens on a non-loopback host or `GOGOCLAW_GATEWAY_BIND`; or
- an enabled channel other than the authenticated Pico/CLI transport uses `allow_from: ["*"]`.

The launcher passes `GOGOCLAW_PUBLIC_EXPOSURE=true` to the managed gateway. Compose passes the host-side `GOGOCLAW_GATEWAY_BIND` value into the standalone gateway, so changing the published bind away from loopback automatically enables public mode. A standalone gateway outside Compose can set `GOGOCLAW_PUBLIC_EXPOSURE` explicitly. Setting it to `false` suppresses listener-based inference, but does not override wildcard channel detection.

In public mode, high-risk state-changing tools require human approval even when `tools.approval` is disabled or does not list them. This includes `exec`, file mutations, subagents, file delivery, skill installation, cron, messaging, and unknown or destructive tools. The normal final response is not an approval request. `tools.approval.yolo` skips human approval on every channel, including requirements from public mode and hooks. It also bypasses the channel, workspace path, and command pattern checks for `exec`. Tool disable rules, explicit hook denials, and configured subprocess isolation still apply.

The launcher logs the detected exposure posture and passes the public-mode flag to the managed gateway. Public mode is a guardrail, not a replacement for the container boundary.

Expose channels and the launcher only when intended, keep `allow_from` narrow, retain exec deny patterns, and review the security logs before inviting untrusted users.

## SSRF and HTTP Proxy Boundary

Direct `web_fetch` and download connections resolve the destination locally and reject loopback, private, link-local, metadata, and other restricted addresses before connecting. They also revalidate redirects.

When an HTTP or SOCKS proxy is configured, the local dial only establishes the first hop to the configured proxy. The proxy may resolve or connect to the final destination itself, so local DNS/IP checks cannot prove that destination is public. Treat an operator-configured proxy as a trusted security boundary and enforce destination ACLs on the proxy when it serves untrusted traffic. `socks5h`, HTTPS `CONNECT`, and normal HTTP proxy requests are in this proxy-resolved category.

The configured proxy hostname is explicitly allowed only as that first hop; it does not authorize arbitrary private destinations through the same context. Enabling a proxy does not relax direct-connection checks.

## Security Best Practices

1. **Never commit `.security.yml`** to version control
2. **Add to .gitignore**: Ensure `.security.yml` is in your `.gitignore` file
3. **Set file permissions**: `chmod 600 ~/.gogoclaw/.security.yml`
4. **Use different keys** for different environments (dev, staging, production)
5. **Rotate keys regularly** and update `.security.yml`
6. **Backup securely**: Encrypt backups containing `.security.yml`. Note that config migrations automatically create date-stamped backups (e.g., `config.json.20260330.bak` and `.security.yml.20260330.bak`)
7. **Review access**: Ensure only authorized users have read access to the file

## API

### loadSecurityConfig

```go
func loadSecurityConfig(cfg *Config, securityPath string) error
```

Merges values from `.security.yml` into an existing `Config`. A missing file is treated as an empty security configuration.

### saveSecurityConfig

```go
func saveSecurityConfig(securityPath string, cfg *Config) error
```

Saves a config's sensitive values to `.security.yml` with `0o600` permissions.

### Channel secret format

Channel secrets use the same nested shape as `config.json`: `channel_list.<name>.settings.<field>`. The loader also accepts the older flat channel-secret format for existing files.

### securityPath

```go
func securityPath(configPath string) string
```

Returns the path to `.security.yml` relative to the config file.

## Example: Complete Configuration

### config.json

```json
{
  "version": 3,
  "agents": {
    "defaults": {
      "workspace": "~/gogoclaw-workspace",
      "model_name": "gpt-5.4"
    }
  },
  "model_list": [
    {
      "model_name": "gpt-5.4",
      "model": "openai/gpt-5.4",
      "api_base": "https://api.openai.com/v1"
    },
    {
      "model_name": "claude-sonnet-4.6",
      "model": "anthropic/claude-sonnet-4.6",
      "api_base": "https://api.anthropic.com/v1"
    }
  ],
  "channel_list": {
    "telegram": {
      "enabled": true,
      "type": "telegram"
    }
  },
  "tools": {
    "web": {
      "brave": {
        "enabled": true
      }
    }
  }
}
```

### .security.yml

```yaml
model_list:
  gpt-5.4:
    api_keys:
      - "sk-proj-actual-openai-key-1"
      - "sk-proj-actual-openai-key-2"
  claude-sonnet-4.6:
    api_keys:
      - "sk-ant-actual-anthropic-key"

channel_list:
  telegram:
    settings:
      token: "1234567890:ABCdefGHIjklMNOpqrsTUVwxyz"

web:
  brave:
    api_keys:
      - "BSAactualbravekey-1"
      - "BSAactualbravekey-2"
  tavily:
    api_keys:
      - "tvly-your-tavily-key"
  glm_search:
    api_key: "your-glm-key"
  baidu_search:
    api_key: "your-baidu-key"
```

## Testing

Run the security configuration tests:

```bash
go test ./pkg/config -run TestSecurityConfig
```

## Troubleshooting

### Error: "failed to load security config"

- Verify `.security.yml` exists in the same directory as `config.json`
- Check the YAML syntax is valid (use a YAML validator)
- Ensure file permissions allow reading

### Error: "model security entry not found"

- Ensure the model name in `config.json` matches exactly in `.security.yml`
- Check that the `model_list` section exists in `.security.yml`
- For models with indexed names (e.g., "gpt-5.4:0"), ensure the exact name is used or check the base name without index
- Verify the YAML structure is correct (proper indentation)

### Multiple API Keys Not Working

- Ensure you're using `api_keys` (plural) in `.security.yml` for models and web tools (except GLMSearch/BaiduSearch)
- Check that the array format is correct in YAML (proper indentation with dashes)
- Remember: Models, Brave, Tavily, Perplexity, Kagi MUST use `api_keys` (array format)
- GLMSearch and BaiduSearch MUST use `api_key` (single string format)

### Load Balancing/Failover Issues

- Verify all API keys in the `api_keys` array are valid
- Check that all keys have the same rate limits and permissions
- Monitor logs to see which keys are being used and failing
- Ensure the `api_keys` array is properly formatted in YAML

### Keys Not Being Applied

- Check that `.security.yml` is in the same directory as `config.json`
- Verify the file permissions allow reading (`chmod 600 ~/.gogoclaw/.security.yml`)
- Ensure the YAML structure matches the expected format
- Check for typos in field names (case-sensitive)
- Verify the model/channel names match exactly (case-sensitive)

## Migration Guide

### Step 1: Backup your config

The system automatically creates a date-stamped backup before saving a migrated config (e.g., `config.json.20260330.bak` and `.security.yml.20260330.bak`). If you prefer a manual backup:

```bash
cp ~/.gogoclaw/config.json ~/.gogoclaw/config.json.backup
```

### Step 2: Create .security.yml

```bash
cp security.example.yml ~/.gogoclaw/.security.yml
```

### Step 3: Fill in your API keys

Edit `~/.gogoclaw/.security.yml` and replace placeholder values with your actual keys.

### Step 4: Remove sensitive fields from config.json

Remove or comment out sensitive fields from `config.json`:
- `api_key` fields from `model_list` entries
- `token` fields from `channels`
- `api_key` fields from `tools.web`
- `token`/`auth_token` fields from `tools.skills`

### Step 5: Set proper permissions

```bash
chmod 600 ~/.gogoclaw/.security.yml
```

### Step 6: Test

```bash
gogoclaw --version
```

### Step 7: Verify functionality

Test your models and channels to ensure everything works correctly.

### Step 8: Clean up (optional)

If everything works, you can delete the backups:
```bash
rm ~/.gogoclaw/config.json.backup
# Also remove auto-generated date-stamped backups if desired:
rm ~/.gogoclaw/config.json.20*.bak ~/.gogoclaw/.security.yml.20*.bak
```

## Advanced: Encrypted API Keys

GoGoClaw supports encrypting API keys in the security file for additional protection.

### Setup

1. Set a passphrase via environment variable:
```bash
export GOGOCLAW_KEY_PASSPHRASE="your-secure-passphrase"
```

2. When saving config, API keys will be encrypted automatically:
```go
SaveConfig(path, config)
```

### Encrypted Format

Encrypted keys are stored as:
```yaml
model_list:
  gpt-5.4:
    api_keys:
      - "enc://encrypted-base64-string"
```

The system automatically decrypts keys at runtime when loading the configuration.

### Benefits

- Additional layer of security
- Keys are encrypted at rest
- Passphrase can be managed separately from the config file

### Important Notes

- Always backup your passphrase securely
- If you lose the passphrase, you'll lose access to encrypted keys
- Use a strong, unique passphrase
- Never commit the passphrase to version control
