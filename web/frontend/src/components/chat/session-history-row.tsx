import {
  IconArchive,
  IconArchiveOff,
  IconChevronRight,
  IconDotsVertical,
  IconFolder,
  IconLoader2,
  IconMessageCircle,
  IconPencil,
  IconPin,
  IconPlus,
  IconSettings,
  IconTrash,
} from "@tabler/icons-react"
import type { TFunction } from "i18next"

import type { ChatProject } from "@/api/projects"
import type { SessionSearchResult, SessionSummary } from "@/api/sessions"
import {
  type HistoryRow,
  SESSION_HISTORY_ROW_HEIGHT,
  SESSION_HISTORY_SEARCH_ROW_HEIGHT,
} from "@/components/chat/session-history-rows"
import { Button } from "@/components/ui/button"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuSub,
  DropdownMenuSubContent,
  DropdownMenuSubTrigger,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"

function positionStyle(
  virtualStart: number,
  height = SESSION_HISTORY_ROW_HEIGHT,
) {
  return {
    position: "absolute" as const,
    top: 0,
    left: 0,
    width: "100%",
    height,
    transform: `translateY(${virtualStart}px)`,
  }
}

interface SearchHistoryRowProps {
  session: SessionSearchResult
  activeSessionId: string
  pendingSessionId?: string
  snippet?: string
  virtualStart: number
  t: TFunction
  onSelectSession: (sessionId: string, title: string) => void
}

export function SearchHistoryRow({
  session,
  activeSessionId,
  pendingSessionId,
  snippet,
  virtualStart,
  t,
  onSelectSession,
}: SearchHistoryRowProps) {
  return (
    <div
      style={positionStyle(virtualStart, SESSION_HISTORY_SEARCH_ROW_HEIGHT)}
      className="group hover:bg-muted flex items-center rounded-md transition-colors"
    >
      <button
        type="button"
        aria-busy={pendingSessionId === session.id || undefined}
        aria-current={activeSessionId === session.id ? "page" : undefined}
        className="focus-visible:ring-ring flex min-h-16 min-w-0 flex-1 items-center gap-2 rounded-md px-2 py-2 text-left focus-visible:ring-2 focus-visible:outline-none"
        onClick={() => onSelectSession(session.id, session.title)}
      >
        <IconMessageCircle className="text-muted-foreground size-4 shrink-0" />
        <span className="block min-w-0 flex-1">
          <span className="block truncate text-sm">{session.title}</span>
          <span className="text-muted-foreground block truncate text-[11px] leading-4">
            {[session.project_name, snippet].filter(Boolean).join(" · ") ||
              t("chat.uncategorized")}
          </span>
        </span>
      </button>
    </div>
  )
}

interface ProjectHistoryRowProps {
  row: Extract<HistoryRow, { kind: "project-header" }>
  virtualStart: number
  onToggleProject: (projectId: string) => void
  onNewChatInProject: (projectId: string) => void
  onOpenSettings: (project: ChatProject) => void
  onDeleteProject: (project: ChatProject) => void
  t: TFunction
}

export function ProjectHistoryRow({
  row,
  virtualStart,
  onToggleProject,
  onNewChatInProject,
  onOpenSettings,
  onDeleteProject,
  t,
}: ProjectHistoryRowProps) {
  const expanded = !row.collapsed
  const project = row.project
  return (
    <div
      style={positionStyle(virtualStart)}
      className="group hover:bg-muted flex items-center rounded-md"
    >
      <button
        type="button"
        className="focus-visible:ring-ring flex min-h-10 min-w-0 flex-1 items-center gap-1.5 rounded-md px-2 text-left focus-visible:ring-2 focus-visible:outline-none [@media(pointer:coarse)]:min-h-11"
        aria-expanded={expanded}
        onClick={() => onToggleProject(row.groupKey)}
      >
        <IconChevronRight
          className={`text-muted-foreground size-3.5 shrink-0 transition-transform duration-[var(--motion-state)] motion-reduce:rotate-0 motion-reduce:transition-none ${expanded ? "rotate-90" : ""}`}
        />
        {project ? (
          <IconFolder className="text-muted-foreground size-4 shrink-0" />
        ) : null}
        <span className="min-w-0 flex-1 truncate text-sm font-medium">
          {row.label}
        </span>
      </button>
      {project && (
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <Button
              variant="ghost"
              size="icon-sm"
              className="text-muted-foreground size-8 shrink-0 [@media(hover:hover)]:opacity-0 [@media(hover:hover)]:group-focus-within:opacity-100 [@media(hover:hover)]:group-hover:opacity-100"
              aria-label={t("chat.projectActions")}
            >
              <IconDotsVertical className="size-4" />
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end" className="min-w-44">
            <DropdownMenuItem onSelect={() => onNewChatInProject(project.id)}>
              <IconPlus />
              {t("chat.newChatInProject")}
            </DropdownMenuItem>
            <DropdownMenuItem onSelect={() => onOpenSettings(project)}>
              <IconSettings />
              {t("chat.projectSettings")}
            </DropdownMenuItem>
            <DropdownMenuSeparator />
            <DropdownMenuItem
              variant="destructive"
              onSelect={() => onDeleteProject(project)}
            >
              <IconTrash />
              {t("chat.deleteProject")}
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      )}
    </div>
  )
}

interface GroupStatusHistoryRowProps {
  row: Extract<HistoryRow, { kind: "group-status" }>
  virtualStart: number
  onRetry: (groupKey: string) => void
  t: TFunction
}

export function GroupStatusHistoryRow({
  row,
  virtualStart,
  onRetry,
  t,
}: GroupStatusHistoryRowProps) {
  return (
    <div
      style={positionStyle(virtualStart)}
      className="text-muted-foreground flex items-center px-2 pl-9 text-xs"
      role={row.status === "error" ? "alert" : undefined}
    >
      {row.status === "loading" && t("chat.loadingHistory")}
      {row.status === "empty" && t("chat.noHistory")}
      {row.status === "error" && (
        <span className="flex min-w-0 flex-1 items-center justify-between gap-2">
          <span>{t("chat.historyLoadFailed")}</span>
          <Button
            variant="ghost"
            size="sm"
            className="h-7 px-2 text-xs"
            onClick={() => onRetry(row.groupKey)}
          >
            {t("chat.historyRetry")}
          </Button>
        </span>
      )}
    </div>
  )
}

interface SessionHistoryRowProps {
  row: Extract<HistoryRow, { kind: "session" }>
  projects: ChatProject[]
  activeSessionId: string
  pendingSessionId?: string
  virtualStart: number
  onSelectSession: (sessionId: string, title: string) => void
  onRename: (session: SessionSummary) => void
  onUpdateSession: (
    sessionId: string,
    update: {
      title?: string
      pinned?: boolean
      project_id?: string | null
      archived?: boolean
    },
  ) => Promise<void> | void
  onDelete: (session: SessionSummary) => void
  t: TFunction
}

export function SessionHistoryRow({
  row,
  projects,
  activeSessionId,
  pendingSessionId,
  virtualStart,
  onSelectSession,
  onRename,
  onUpdateSession,
  onDelete,
  t,
}: SessionHistoryRowProps) {
  const session = row.session
  const isOpening = pendingSessionId === session.id
  return (
    <div
      style={positionStyle(virtualStart)}
      className={`group hover:bg-muted flex items-center rounded-md transition-colors ${session.id === activeSessionId ? "bg-muted font-medium" : ""}`}
    >
      <button
        type="button"
        aria-busy={isOpening || undefined}
        aria-current={session.id === activeSessionId ? "page" : undefined}
        className="focus-visible:ring-ring flex min-h-10 min-w-0 flex-1 items-center gap-2 rounded-md py-2 pr-2 pl-9 text-left focus-visible:ring-2 focus-visible:outline-none [@media(pointer:coarse)]:min-h-11"
        onClick={() => onSelectSession(session.id, session.title)}
      >
        {isOpening ? (
          <IconLoader2 className="text-muted-foreground size-3.5 shrink-0 animate-spin motion-reduce:animate-none" />
        ) : session.pinned ? (
          <IconPin className="text-accent size-3.5 shrink-0" />
        ) : (
          <IconMessageCircle className="text-muted-foreground size-4 shrink-0" />
        )}
        <span className="block min-w-0 flex-1 truncate text-sm">
          {session.title}
        </span>
      </button>
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <Button
            variant="ghost"
            size="icon-sm"
            className="text-muted-foreground size-8 shrink-0 [@media(hover:hover)]:opacity-0 [@media(hover:hover)]:group-focus-within:opacity-100 [@media(hover:hover)]:group-hover:opacity-100"
            aria-label={t("chat.sessionActions")}
          >
            <IconDotsVertical className="size-4" />
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end" className="min-w-44">
          <DropdownMenuItem onSelect={() => onRename(session)}>
            <IconPencil />
            {t("chat.renameSession")}
          </DropdownMenuItem>
          <DropdownMenuItem
            onSelect={() =>
              void onUpdateSession(session.id, { pinned: !session.pinned })
            }
          >
            <IconPin />
            {session.pinned ? t("chat.unpinSession") : t("chat.pinSession")}
          </DropdownMenuItem>
          <DropdownMenuSub>
            <DropdownMenuSubTrigger>
              <IconFolder />
              {t("chat.moveToProject")}
            </DropdownMenuSubTrigger>
            <DropdownMenuSubContent className="min-w-44">
              <DropdownMenuItem
                disabled={!session.project_id}
                onSelect={() =>
                  void onUpdateSession(session.id, { project_id: null })
                }
              >
                {t("chat.uncategorized")}
              </DropdownMenuItem>
              {projects.map((project) => (
                <DropdownMenuItem
                  key={project.id}
                  disabled={session.project_id === project.id}
                  onSelect={() =>
                    void onUpdateSession(session.id, {
                      project_id: project.id,
                    })
                  }
                >
                  <IconFolder />
                  <span className="truncate">{project.name}</span>
                </DropdownMenuItem>
              ))}
            </DropdownMenuSubContent>
          </DropdownMenuSub>
          <DropdownMenuItem
            onSelect={() =>
              void onUpdateSession(session.id, {
                archived: !session.archived,
              })
            }
          >
            {session.archived ? <IconArchiveOff /> : <IconArchive />}
            {session.archived
              ? t("chat.unarchiveSession")
              : t("chat.archiveSession")}
          </DropdownMenuItem>
          <DropdownMenuSeparator />
          <DropdownMenuItem
            variant="destructive"
            onSelect={() => onDelete(session)}
          >
            <IconTrash />
            {t("chat.deleteSession")}
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>
    </div>
  )
}
