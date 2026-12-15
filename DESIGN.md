# GoGoClaw Web Design System

## Direction

GoGoClaw is a bot workspace. The Main Bot is the single external identity; internal bots are the workers it can call. The interface borrows the direct, quiet structure of a modern bot client: a persistent navigation rail, a clear roster of identities, a focused conversation column, and one place for operational data and configuration.

The visual language is graphite neutral with one violet work accent. Character comes from layout, typography, local vector avatars and precise status language. Avoid dashboard ornament, stacked floating cards, glow, status color washes, tracked-capital labels, idle motion and fictional "online employee" presence.

## Themes

Light is the default theme. Dark mode preserves the same hierarchy with neutral charcoal surfaces. Both themes are defined in `web/frontend/src/index.css`.

| Role | Light token | Dark token | Use |
| --- | --- | --- | --- |
| Canvas | `--background: oklch(0.985 0.0015 285)` | `oklch(0.145 0.006 285)` | Page ground |
| Surface | `--card: oklch(0.998 0.001 285)` | `oklch(0.185 0.007 285)` | Panels, menus, cards |
| Popover | `--popover: oklch(0.998 0.001 285)` | `oklch(0.205 0.007 285)` | Menus and dialogs |
| Sidebar | `--sidebar: oklch(0.955 0.003 285)` | `oklch(0.125 0.006 285)` | Navigation rail |
| Text | `--foreground: oklch(0.18 0.006 285)` | `oklch(0.955 0.003 285)` | Primary copy |
| Muted text | `--muted-foreground: oklch(0.43 0.008 285)` | `oklch(0.70 0.009 285)` | Secondary copy |
| Border | `--border: oklch(0.895 0.004 285)` | `oklch(0.275 0.008 285)` | Hairlines and control boundaries |
| Primary / accent | `oklch(0.52 0.19 292)` | `oklch(0.70 0.17 292)` | Focus, selection, real work |
| Success | `--success: oklch(0.47 0.12 145)` | `oklch(0.73 0.15 150)` | Gateway health |
| Warning | `--warning: oklch(0.50 0.12 70)` | `oklch(0.80 0.14 80)` | Waiting and recoverable attention |
| Destructive | `--destructive: oklch(0.56 0.19 25)` | `oklch(0.66 0.19 25)` | Failure or destructive action |
| Chat canvas | `--chat-canvas: oklch(0.995 0.001 285)` | `oklch(0.17 0.006 285)` | Conversation ground |
| User message | `--chat-user: oklch(0.955 0.003 285)` | `oklch(0.245 0.008 285)` | User bubble |
| Composer | `--chat-composer: oklch(0.998 0.001 285)` | `oklch(0.225 0.008 285)` | Message composer |
| Code surface | `--code-surface: oklch(0.19 0.006 250)` | `oklch(0.13 0.006 250)` | Logs and code blocks |

Components use semantic roles only. Tailwind palette literals such as `emerald-500` or `zinc-950` are not status tokens. Status is always reinforced by text or an icon, never color alone.

## Typography

- UI: `Inter Variable`, then `Microsoft YaHei UI` / `PingFang SC`, `system-ui`, sans-serif.
- Data and code: `ui-monospace`, monospace.
- Page title: 14px / 20px, semibold, tight tracking.
- Section title: 14px / 20px, semibold. Sentence case only.
- Body and controls: 14px / 20-22px. Assistant reading copy is 16px / 26px.
- Meta: 12px / 16px, muted. Roster metadata may use 11px / 16px.
- Code and IDs: 11-12px monospace.

Do not use all-caps eyebrow labels or decorative letter spacing. Acronyms and machine identifiers may retain their conventional casing.

## Spacing And Layout

- Base step: 4px. Closed set: 0, 4, 6, 8, 10, 12, 16, 24, 32, 48, 64.
- Screen padding: 16px mobile, 24px tablet and desktop.
- Item gap: 6-12px. Group gap: 16-24px. Panel padding is at least the largest internal gap.
- Reading column and composer: 768px (`max-w-3xl`). Settings content columns cap at 768-1024px. Operational lists may expand to the available width.
- Header height: 48px. Controls: 24px compact icon, 32px standard, 40px form control, 44px touch-preferred.
- Desktop app sidebar: 256px, always expanded. Mobile drawer below 768px.
- Settings category rail: 208px at 1024px and wider; below 1024px it becomes one horizontal scroll strip above the category content.
- Conversation history rail: 240px at 1024px and wider, with six overscan rows of windowing. Below 1024px it becomes a left Sheet.
- Supported verification matrix: 320x800, 375x812, 768x1024, 1024x768, 1280x800, 1440x900, 1920x1080; browser zoom 100% and 150%; light and dark themes; reduced motion.

## Shape And Depth

- Radius tokens: `--radius-sm` 6px, `--radius-md` 10px, `--radius-lg` 16px, `--radius-xl` 24px.
- Buttons, inputs and compact controls use `rounded-md` (10px) or `rounded-lg` (16px) for larger list rows.
- User bubbles and the composer use 24px corners. Assistant replies stay unboxed.
- Badges use full pills or `rounded-md`; avoid 2xl and 3xl on operational panels other than chat bubbles.
- Use 1px borders. Shadows are limited to `shadow-xs` on overlays, composer and selected emphasis. Hover does not lift or cast a larger shadow.
- Nested containers must express a real object or group. Settings use spacing and aligned label/control columns, not a card per row or full-width separators under every section title.

## Motion

- Press: 90ms minimum visible press, 2px travel with scale near 0.97 and a subtle radial fill from the pointer or keyboard origin.
- Return: 420ms lightly overshooting spring.
- State, color and focus: 140ms ease-out. Large surface fades: 280ms standard curve.
- Motion is limited to feedback, causality, orientation, value change or real activity. No ambient ping, breathing glow, decorative reveal or `transition: all`.
- A bot whose backend status is `running` receives one restrained animated ring. Waiting, failed and unavailable avatars keep a static status ring. Idle avatars carry no ring.
- While a turn is running, only the current collapsed process row may use the restrained text highlight. Settled rows remain static.
- Reduced motion removes spatial transforms, stops avatar and process animations and shortens transitions to 1ms.

## Bot Identity And Status

- The Main Bot is unique per instance and is the only bot that can own external channel replies. Only Main Bot surfaces connected external channels, and only on the Main Bot detail settings and Bots list.
- Internal bots are separated from the Main Bot in the roster, the Bots page and settings. They never display channel connections or fictional presence.
- Every bot has one of 12 closed local vector avatar presets: `bolt`, `cloud`, `compass`, `ember`, `gem`, `leaf`, `moon`, `moss`, `orbit`, `spark`, `star`, `wave`. No remote avatars or avatar uploads exist. Missing avatars fall back deterministically from the bot ID.
- Avatar sizes: xs 24px, sm 32px, md 40px, lg 48px, xl 64px.
- Status is derived from server facts, never timers: `waiting` (approval or user action), `failed`, `running`, `unavailable` (no available model), otherwise `idle`.
- Status text always accompanies the status dot: Waiting, Failed, Working, Unavailable, Idle in English; 等待处理, 失败, 执行中, 不可用, 空闲 in Chinese.
- Bot IDs are immutable. Creation validates 1-32 lowercase letters, numbers, hyphens or underscores. Editing changes name, description, instructions, avatar, model, tools and skills.
- Tools and skills have three states: inherit global (`null`), explicit selection, or explicit empty list. The editor must preserve the distinction.
- Archiving is unavailable for the Main Bot, any bot still enabled by a channel, and any bot with unresolved work or approvals. Archived bots open read-only history and live in Settings → Archived bots, where they can be restored.

## Navigation

- The app sidebar contains only Inbox, the Bot list, New Bot and Settings. Models, channels, Hub, skills, tools, logs, usage, sessions and configuration live under `/settings`.
- Inbox shows the unread count. It loads from `/api/inbox` and refreshes from the resource invalidation stream; it does not poll.
- The Bot roster shows Main Bot first, then internal bots, with avatar, compact status and active work counts. Rows are 44px or compact two-line rows where counts exist.
- The Bots page groups Main Bot and internal bots. It exposes New Bot and Settings → Archived bots.
- Settings has its own category navigation: General, Configuration, Models, Channels, Hub, Skills, Tools, Logs, Usage, Sessions and Archived bots. Legacy paths under `/models`, `/channels`, `/agent`, `/config`, `/logs`, `/usage`, `/sessions` and `/chat` redirect to the matching settings or bot workspace destination.
- The app header keeps brand, gateway status text and dot, and gateway start, stop and restart. Appearance, language, documentation and sign out live in Settings → General.

## Conversation Workspace

Chat follows a ChatGPT-like reading layout: neutral canvas, subtle user bubbles, unboxed assistant replies, a 768px reading column and composer, and 24px bubble and composer radii. The bot header owns bot avatar, name, status and settings; the generic per-message model picker is removed.

- `/bots/$botId` opens the bot workspace. If the active conversation belongs to another bot, the page creates a fresh conversation bound to the routed bot through both the session and WebSocket `agent_id`.
- History is scoped to the current bot through `bot_id` on session list and search requests. Projects, cursor pagination, pinning, renaming, moving and archiving remain available.
- A new conversation binds to the current bot and cannot switch bots later. Hand-off requires a new conversation or an explicit delegated work item.
- Archived bots render their history and empty conversations read-only without opening a live socket. Restoring the bot resumes the connection.
- Channel conversations are fixed to the Main Bot. The header names the bot, the conversation banner names the channel, and the composer only adds operator instructions into the Main Bot's model context; it never sends participant-facing messages.
- The Main Bot web conversation exposes one conversation-control Sheet for linking work conversations and managing delegated tasks. Internal bots do not show it.
- Inbox opens a session through `switchChatSession` first, then navigates to the owning bot's page. This preserves the exact conversation instead of creating a new chat.
- Assistant turns keep one reply row. Thought and tool steps stay chronological inside a collapsible process row; copy, feedback, regenerate and branch controls appear once below the reply. Sources and project material provenance render separately.
- Attachments support images and files through upload, drag/drop and paste, with pending and failed states kept in the composer. Long histories use server cursors and DOM windowing while preserving the viewport anchor.

## Settings Experience

- General: theme (light/dark), language (English/简体中文), documentation link and sign out with confirmation.
- Configuration: visual gateway configuration with the raw JSON editor as a sub-route (`/settings/raw`), reachable from the configuration header.
- Models: provider configuration, default model chain, catalog and model tests.
- Channels: channel directory with enabled state, then per-channel configuration including policy limits. All enabled external channels share the Main Bot identity.
- Hub, Skills, Tools, Logs, Usage, Sessions: existing operational tools embedded in the settings shell with their own page headers and scrolling.
- Archived bots: list of archived bots with open and restore actions.
- Settings preserve persistent labels and left-aligned controls. Hints appear only for limits, consequences, formats or recovery steps. Loading skeletons match final geometry; failures expose retry actions.

## Accessibility

- Icon-only controls require an accessible name and at least a 24x24px target; touch interfaces prefer 44x44px.
- Hover and focus tooltips are not used. Disabled reasons and actionable errors stay visible in the page or associated with the control.
- The active navigation item uses `aria-current="page"` or `data-active` plus a visible selected state, never color alone.
- Focus is always visible with a 2px ring using `--ring`. Keyboard activation keeps the pressed feedback.
- Reduced motion preserves selected and pressed state while removing travel, scale and looping animations.
- Settings and bot forms use native labels and fieldsets. The avatar picker is a fieldset of `aria-pressed` buttons with 44px targets.

## Voice

Use direct sentence case. Name the object and the action. Avoid page introductions that restate the title, repeated helper text, marketing claims, emoji labels and decorative punctuation. Errors state what failed and what the user can do next.

## Code Mapping

- Tokens: `web/frontend/src/index.css` (`:root`, `.dark`, `@theme inline`).
- Shared controls: `web/frontend/src/components/ui/*`.
- Bot identity and settings: `web/frontend/src/components/bot/*`.
- Settings shell and pages: `web/frontend/src/components/settings/*`.
- Main navigation: `web/frontend/src/components/app-sidebar.tsx`, `web/frontend/src/components/app-header.tsx`.
- Brand assets: `assets/logo.svg`, `web/frontend/public/logo.svg`, favicon and PWA assets under `web/frontend/public/`.
- Motion feedback: `web/frontend/src/lib/interaction-feedback.ts` plus the global interaction styles in `index.css`.

## Known Exceptions

- Logs and code blocks use a fixed dark code surface in both themes for stable syntax-reading contrast.
- Hardware, channel and provider names retain their official casing when shown as product names.
- "Main Bot" is the role name and may stay untranslated in the identity line even in Chinese UI.
- Real channel delivery, real Safari and screen-reader verification are reported separately from database and simulated browser tests.
