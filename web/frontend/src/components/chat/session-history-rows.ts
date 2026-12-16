import type { ChatProject } from "@/api/projects"
import type { SessionSearchResult, SessionSummary } from "@/api/sessions"
import type { SessionHistoryGroupState } from "@/hooks/use-session-history"

const UNCATEGORIZED_KEY = "none"
export const SESSION_HISTORY_ROW_HEIGHT = 40
export const SESSION_HISTORY_SEARCH_ROW_HEIGHT = 64

export type HistoryItem = SessionSummary | SessionSearchResult

export type HistoryRow =
  | {
      kind: "project-header"
      key: string
      project?: ChatProject
      label: string
      groupKey: string
      collapsed: boolean
    }
  | {
      kind: "session"
      key: string
      session: SessionSummary
      groupKey: string
      groupIndex: number
    }
  | {
      kind: "group-status"
      key: string
      groupKey: string
      status: "loading" | "empty" | "error"
    }

export function itemSnippet(item: HistoryItem): string | undefined {
  return "snippet" in item ? item.snippet : undefined
}

export function groupRows(
  projects: ChatProject[],
  groups: Record<string, SessionHistoryGroupState>,
  collapsedProjects: Record<string, boolean>,
  uncategorizedLabel: string,
): HistoryRow[] {
  const rows: HistoryRow[] = []
  const folders = [
    { key: UNCATEGORIZED_KEY, label: uncategorizedLabel, project: undefined },
    ...projects.map((project) => ({
      key: project.id,
      label: project.name,
      project,
    })),
  ]
  for (const folder of folders) {
    const isCollapsed = collapsedProjects[folder.key] !== false
    rows.push({
      kind: "project-header",
      key: `folder:${folder.key}`,
      project: folder.project,
      label: folder.label,
      groupKey: folder.key,
      collapsed: isCollapsed,
    })
    if (isCollapsed) continue
    const group = groups[folder.key]
    if (!group || (!group.hasLoaded && group.isLoading)) {
      rows.push({
        kind: "group-status",
        key: `status:${folder.key}:loading`,
        groupKey: folder.key,
        status: "loading",
      })
      continue
    }
    for (const [groupIndex, session] of group.items.entries()) {
      rows.push({
        kind: "session",
        key: `session:${session.id}`,
        session,
        groupKey: folder.key,
        groupIndex,
      })
    }
    if (group.loadError || group.isLoading || group.items.length === 0) {
      const status = group.loadError
        ? "error"
        : group.isLoading
          ? "loading"
          : "empty"
      rows.push({
        kind: "group-status",
        key: `status:${folder.key}`,
        groupKey: folder.key,
        status,
      })
    }
  }
  return rows
}
