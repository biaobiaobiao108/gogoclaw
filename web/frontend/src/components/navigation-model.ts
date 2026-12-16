export type WorkspaceSection = "runs" | "capabilities" | "settings"

export interface SecondaryNavItem {
  to: string
}

export const RUNS_SECONDARY_ITEMS: readonly SecondaryNavItem[] = [
  { to: "/runtime" },
  { to: "/logs" },
  { to: "/usage" },
]

export const CAPABILITIES_SECONDARY_ITEMS: readonly SecondaryNavItem[] = [
  { to: "/agent/tools" },
  { to: "/agent/skills" },
  { to: "/agent/hub" },
]

export const SETTINGS_SECONDARY_ITEMS: readonly SecondaryNavItem[] = [
  { to: "/settings" },
  { to: "/models" },
  { to: "/channels" },
  { to: "/config" },
]

export function isChatPath(path: string) {
  return path === "/chat"
}

export function isSessionsPath(path: string) {
  return path === "/sessions"
}

export function isRunsPath(path: string) {
  return path === "/runtime" || path === "/logs" || path === "/usage"
}

export function isCapabilitiesPath(path: string) {
  return path === "/agent" || path.startsWith("/agent/")
}

export function isSettingsPath(path: string) {
  return (
    path === "/settings" ||
    path === "/models" ||
    path === "/channels" ||
    path.startsWith("/channels/") ||
    path === "/config" ||
    path.startsWith("/config/")
  )
}

export function sectionForPath(path: string): WorkspaceSection | null {
  if (isRunsPath(path)) return "runs"
  if (isCapabilitiesPath(path)) return "capabilities"
  if (isSettingsPath(path)) return "settings"
  return null
}

export function secondaryItemsForSection(section: WorkspaceSection | null) {
  if (section === "runs") return RUNS_SECONDARY_ITEMS
  if (section === "capabilities") return CAPABILITIES_SECONDARY_ITEMS
  if (section === "settings") return SETTINGS_SECONDARY_ITEMS
  return []
}

export function isPrimaryRouteActive(path: string, to: string) {
  if (to === "/chat") return isChatPath(path)
  if (to === "/sessions") return isSessionsPath(path)
  if (to === "/runtime") return isRunsPath(path)
  if (to === "/agent/tools") return isCapabilitiesPath(path)
  if (to === "/settings") return isSettingsPath(path)
  return false
}

export function isSecondaryRouteActive(path: string, to: string) {
  if (to === "/channels") {
    return path === "/channels" || path.startsWith("/channels/")
  }
  if (to === "/config") {
    return path === "/config" || path.startsWith("/config/")
  }
  if (to === "/agent/tools") {
    return path === "/agent" || path === "/agent/tools"
  }
  return path === to
}
