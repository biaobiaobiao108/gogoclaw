# GoGoClaw Web Design System

## Direction

GoGoClaw is a calm conversation workspace for running and supervising agents. A narrow history sidebar provides orientation, the conversation owns a white canvas, and controls recede until needed. The visual target is a current consumer AI workspace: neutral surfaces, generous reading space, compact navigation, and coral only on the user's own messages. Do not use decorative dashboards, gradients, glass blur, glow, floating card stacks, blue selection rails, or ambient motion.

Target qualities: quiet, composed, legible. Avoid: settings scattered through navigation, ornamental status chrome, and generic dashboard grids.

## Brand Mark

The mark is a speech bubble with three coral claw cuts on a white rounded tile. Conversation uses Text, the claw uses Signal, and the tile uses Surface with a Border seam. Maskable app icons use a full-bleed Canvas with the mark scaled inside the safe area.

## Themes

Light is the default. The dark rail stays distinct from the canvas in both themes.

| Role | Light | Dark | Use |
| --- | --- | --- | --- |
| Canvas | `#f7f7f4` | `#212121` | Page ground |
| Surface | `#ffffff` | `#212121` | Conversation canvas and controls |
| Popover | `#ffffff` | `#2b2b2b` | Menus, dialogs, sheets |
| Text | `#202123` | `#f2f2f0` | Primary content |
| Muted text | `#6b6f76` | `#a9abad` | Supporting facts |
| Border | `#e3e5e1` | `#383838` | Structural seams |
| Input | `#8b918b` | `#777b7c` | Control boundaries |
| Selected area | `#ececec` | `#303030` | Active navigation |
| Focus | `#3867e8` | `#8aa8ff` | Keyboard focus and links |
| Signal | `#f06b55` | `#f06b44` | User messages and intervention |
| Signal text | `#201512` | `#1b120f` | Text on signal surfaces |
| Success | `#26734d` | `#69b88d` | Healthy state |
| Warning | `#9a5a12` | `#dca34a` | Recoverable attention |
| Destructive | `#bd352f` | `#f0786e` | Failure and destructive action |
| Code surface | `#151916` | `#0b0e0c` | Logs and code |

Primary actions use ink. Blue is reserved for focus and links. Coral marks the user's message and work that needs intervention. Navigation selection uses neutral grey. Status always includes text or an icon. Tailwind palette literals are not semantic tokens. The rail ground equals Canvas in light and `#171717` in dark. Sidebar seam tokens are `#e3e5e1`/`#303030` (border) and `#ececec`/`#2f2f2f` (accent). Code foreground is `#e9ede7`; code muted text is `#a1aaa2` in light and `#99a29a` in dark.

## Typography

- UI: `Inter Variable`, then `Microsoft YaHei UI` / `PingFang SC`, `system-ui`, sans-serif.
- Data and code: `ui-monospace`, `SFMono-Regular`, `Consolas`, monospace.
- Page title: 24px / 32px semibold; 20px on narrow screens.
- Section title: 15px / 22px semibold.
- Controls and body: 14px / 20px.
- Conversation body: 16px / 26px.
- Meta and code IDs: 12px / 16px.

Use conventional casing. Do not use tracked uppercase labels, editorial serif headlines, or decorative letter spacing.

## Spacing And Geometry

- Base step: 4px. Closed set: 0, 4, 8, 12, 16, 20, 24, 32, 48, 64.
- Conversation history sidebar: 248px desktop. It becomes an accessible sheet below the desktop breakpoint.
- All workspaces share a 248px rail on desktop and five-item bottom navigation below 768px.
- Sections with secondary pages nest those links in the desktop rail and show a horizontal strip above the page header on mobile.
- Workspace header: 64px. Screen padding: 16px mobile, 24px tablet, 32px desktop.
- Reading column: 768px. Form column: 896px. Operational lists fill available width.
- Controls: 32px compact, 36px standard, and at least 44px on coarse pointers.
- Supported matrix: 320x800, 375x812, 768x1024, 1024x768, 1280x800, 1440x900, 1920x1080; 100%, 150%, and 200% zoom.
- Controls use 4px radii. Popovers and dialogs use 8px. User messages use 22px and the docked composer uses 28px on its top corners, flush with the viewport bottom.
- Use 1px borders. Shadows belong only to overlays. Hover changes color and boundary, never elevation.
- The application shell declares `100vh` before `100dvh`, so embedded browsers without dynamic viewport units still keep the composer at the viewport bottom.

## Shell And Navigation

The desktop shell has one 248px rail with five primary destinations: Chat, Sessions, Runs, Capabilities, and Settings. Runs owns Overview, Logs, and Usage. Capabilities owns Tools, Skills, and Skill Hub. Settings owns General, Models, Channels, and System configuration. The current section's secondary links appear nested under its primary item. The command palette trigger sits at the rail footer.

Below 768px, a fixed 60px bottom navigation keeps all five primary destinations visible. Sections with secondary pages show a 48px horizontal strip above the page header. Chat uses its conversation header instead.

Chat has no title bar. Conversation history occupies the desktop rail between primary navigation and the command palette trigger; the header can collapse that rail. On mobile, history opens as a sheet from the header. Model choice sits at the top right and the conversation begins immediately. Other workspaces have one functional header for the title, actions, and save state. Theme, language, documentation, logout, and gateway controls live in Settings, General, or Runs.

The command palette opens from the rail footer, mobile headers, or Ctrl/Cmd+K. It navigates pages, switches sessions, starts a new chat, and toggles the theme. Ctrl/Cmd+Shift+O starts a new chat.

Navigation shows no status decoration while the gateway is healthy. Stopped, starting, failed, or restart-required states appear with text and open Runs. Chat remains usable for reading when the gateway is stopped and explains how to start it.

History belongs to Chat and remains separate from primary navigation. Projects and conversations share one tree. All Sessions provides search and archive management. New Chat always starts an uncategorized conversation.

## Components

- Use existing shadcn/Radix primitives and Tabler icons. Rebuild their appearance through shared components; do not redraw standard icons.
- Operational sections are separated by space and rules, not a border around every group. Models, tools, and marketplace results use full-width ruled rows; skill collections may use a 1/2/3-column card grid.
- Buttons, fields, selects, tabs, menus, dialogs, skeletons, and empty states use the same control sizes and radii. Icon-only controls require an accessible name.
- Settings use persistent labels, aligned control columns, and a maximum width of 896px. Hints appear only for limits, formats, consequences, or recovery.
- Chat uses an open assistant canvas and compact right-aligned coral user messages. The rounded composer and reading column share an edge. Process steps stay inline with their reply. Approvals and recovery controls render next to the affected turn.
- The composer dock overlays the conversation viewport and sits flush with its bottom edge. The reading column and composer share the same center line, including when a classic scrollbar is present. Scroll content reserves the measured dock height at its end so the final reply can always scroll fully above the composer.
- Upload surfaces show a labeled picker and a drop zone, with drag, pending, ready, failed, and retry states visible without hover.
- Loading skeletons match final geometry. Errors state what failed and how to recover. Empty states start the task without marketing copy.

## Motion

- Press: visible response within 90ms, 1px travel, scale 0.98, and a subtle pointer-origin fill.
- State and focus: 140ms ease-out. Menus and sheets: 180ms standard easing. Large surfaces: 220ms.
- Return: 180ms standard easing without overshoot.
- Motion identifies feedback, causality, orientation, value change, or real activity. Do not use ambient motion, shimmer, or decorative entrance reveals.
- Reduced motion keeps pressed and selected states, removes spatial transforms, and shortens transitions to 1ms.

## Voice

Use direct sentence case. Name the object and the action. Remove introductions that repeat the title, filler helper text, marketing claims, emoji labels, and decorative punctuation. Errors name the failure and the next available action.

## Code Mapping

- Tokens: `web/frontend/src/index.css`.
- Shell and navigation: `web/frontend/src/components/app-layout.tsx` and adjacent shell components.
- Shared controls: `web/frontend/src/components/ui/*`.
- Brand assets: `assets/logo.svg`, `web/frontend/public/logo.svg`, and PWA assets under `web/frontend/public/`.
- Motion feedback: `web/frontend/src/lib/interaction-feedback.ts` and global interaction styles in `index.css`.

## Known Exceptions

- Logs and code blocks keep a fixed dark surface in both themes.
- Provider and hardware names retain their official casing.

The conversation column, inline process history, citations, attachments, approval recovery, server cursor pagination, windowed history rows, project tree behavior, and file upload states remain functional contracts even when their presentation changes.
