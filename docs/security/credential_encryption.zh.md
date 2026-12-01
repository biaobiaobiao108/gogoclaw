> 返回 [README](../project/README.zh.md)

# 凭据加密

GoGoClaw 支持对 `model_list` 配置条目中的 `api_key` 值进行加密。
新加密值使用 `enc://v2:<base64>` 格式，并在加载时自动解密。

---

## 快速开始

**1. 设置密码短语**

```bash
export GOGOCLAW_KEY_PASSPHRASE="your-passphrase"
```

**2. 加密 API 密钥**

运行 `gogoclaw onboard` — 它会提示你输入密码短语并生成 SSH 密钥，
然后在下一次 `SaveConfig` 调用时自动重新加密配置中所有明文 `api_key` 条目。生成的加密值如下所示：

```
enc://v2:AAAA...base64...
```

**3. 将输出粘贴到你的配置中**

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

## 支持的 `api_key` 格式

| 格式 | 示例 | 行为 |
|------|------|------|
| 明文 | `sk-abc123` | 直接使用 |
| 文件引用 | `file://openai.key` | 从配置文件所在目录读取内容 |
| 加密 | `enc://v2:<base64>` | 当前 Argon2id 格式，使用 `GOGOCLAW_KEY_PASSPHRASE` 与 SSH 密钥解密 |
| 旧版加密 | `enc://<base64>` | 仅用于 HKDF 兼容读取；下次保存且密码短语可用时改写为 v2 |
| 空值 | `""` | 原样传递 |

---

## 加密设计

### 密钥派生

新值使用 **Argon2id**，密码短语和 SSH 私钥都是必需输入。

```
sshHash = SHA256(ssh_private_key_file_bytes)
passwordSecret = HMAC-SHA256(key=sshHash, message=passphrase)
argonSalt      = SHA256("gogoclaw-credential-v2-salt" || salt || sshHash)
aes_key        = Argon2id(passwordSecret, argonSalt, time=3, memory=64 MiB, threads=2, 32 bytes)
```

`time=3` 表示对配置的 64 MiB 内存块执行三轮计算。

旧值使用 `HKDF-SHA256(HMAC-SHA256(sshHash, passphrase), salt, info="gogoclaw-credential-v1")`，该路径仅保留用于解密兼容。

### 加密

```
AES-256-GCM(key=aes_key, nonce=random[12], plaintext=api_key)
```

### 传输格式

```
enc://v2:<base64( salt[16] + nonce[12] + ciphertext )>
```

| 字段 | 大小 | 描述 |
|------|------|------|
| `salt` | 16 字节 | 每次加密随机生成；与 SSH 密钥哈希共同扩展为 Argon2id 盐 |
| `nonce` | 12 字节 | 每次加密随机生成；AES-GCM IV |
| `ciphertext` | 可变 | AES-256-GCM 密文 + 16 字节认证标签 |

GCM 认证标签会自动附加到密文之后。任何篡改都会导致解密失败并报错，而不是返回损坏的明文。

### 性能

Argon2id 每次派生会有意使用 64 MiB 内存、执行三轮计算并使用两个 lane。实际耗时取决于部署设备的 CPU 与内存带宽，应在目标设备上测量。启动时每解析一个加密值都会执行这项计算；GoGoClaw 不声明固定的毫秒结果。

---

## SSH 密钥与密码短语

当提供 SSH 私钥时，破解加密需要**同时具备**：

1. **密码短语** (`GOGOCLAW_KEY_PASSPHRASE`)
2. **SSH 私钥文件**

这意味着仅泄露配置文件不足以恢复 API 密钥，但**不代表弱密码短语是安全的**：如果配置文件和 SSH 私钥同时泄露，攻击者可以针对 Argon2id 离线猜测密码短语。请使用长度足够且与 SSH 密钥无关的独立密码短语。

### 威胁模型

| 攻击者拥有 | 能否解密？ |
|------------|-----------|
| 仅配置文件 | 否 — 需要密码短语 + SSH 密钥 |
| 仅 SSH 密钥 | 否 — 需要密码短语 |
| 仅密码短语 | 否 — 需要 SSH 密钥 |
| 配置文件 + SSH 密钥，但没有密码短语 | 不能直接解密，但可离线猜测密码短语；密码短语强度是剩余安全边界 |
| 配置文件 + SSH 密钥 + 密码短语 | 是 — 完全泄露 |

---

## 环境变量

| 变量 | 是否必需 | 描述 |
|------|----------|------|
| `GOGOCLAW_KEY_PASSPHRASE` | 是（用于 `enc://`） | 用于密钥派生的密码短语 |
| `GOGOCLAW_SSH_KEY_PATH` | 否 | SSH 私钥路径。如未设置，自动从 `~/.ssh/gogoclaw_ed25519.key` 检测 |

### SSH 密钥自动检测

如果未设置 `GOGOCLAW_SSH_KEY_PATH`，GoGoClaw 会查找专用密钥：

```
~/.ssh/gogoclaw_ed25519.key
```

此专用文件避免与用户现有的 SSH 密钥冲突。
运行 `gogoclaw onboard` 可自动生成该密钥。

`os.UserHomeDir()` 用于跨平台主目录解析（在 Windows 上读取 `USERPROFILE`，在 Unix/macOS 上读取 `HOME`）。

> **注意：** SSH 密钥文件是凭据加密的必要条件。如果未找到密钥且未设置 `GOGOCLAW_SSH_KEY_PATH`，加密/解密将失败。运行 `gogoclaw onboard` 可自动生成密钥。

---

## 迁移

由于必需的密钥材料是 `GOGOCLAW_KEY_PASSPHRASE` 和 SSH 私钥文件，迁移非常简单：

1. 将配置文件复制到新机器。
2. 将 `GOGOCLAW_KEY_PASSPHRASE` 设置为相同的值。
3. 将 SSH 私钥文件复制到相同路径（或将 `GOGOCLAW_SSH_KEY_PATH` 设置为新位置）。

迁移后旧版 `enc://` 值仍可读取。下一次在密码短语可用时保存配置，会自动改写为当前的 `enc://v2:` 格式，无需手动重新加密。

---

## 安全注意事项

- **密码短语和 SSH 密钥都是必需的。** 缺少任一输入都无法解密。如果密钥不存在，运行 `gogoclaw onboard` 生成。
- **密码短语仍是安全边界。** 如果配置和 SSH 密钥一起泄露，高强度且独立的密码短语才使离线猜测不可行。
- **SSH 密钥在运行时为只读。** GoGoClaw 不会写入或修改 SSH 密钥文件。
- **仍然支持明文密钥。** 不使用 `enc://` 的现有配置不受影响。
- **传输格式显式带版本。** 当前值带 `enc://v2:` 前缀；不带版本段的 `enc://` 值是仅保留读取兼容的旧格式。
