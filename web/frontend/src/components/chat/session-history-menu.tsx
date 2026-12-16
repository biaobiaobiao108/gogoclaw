import {
  IconArchive,
  IconArchiveOff,
  IconFolderPlus,
  IconPlus,
  IconSearch,
} from "@tabler/icons-react"
import { useVirtualizer } from "@tanstack/react-virtual"
import { useAtomValue } from "jotai"
import { selectAtom } from "jotai/utils"
import {
  memo,
  useCallback,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from "react"
import { createPortal } from "react-dom"
import { useTranslation } from "react-i18next"

import type { ChatProject } from "@/api/projects"
import {
  searchSessions,
  type SessionSearchResult,
  type SessionSummary,
} from "@/api/sessions"
import { SessionHistoryDialogs } from "@/components/chat/session-history-dialogs"
import {
  GroupStatusHistoryRow,
  ProjectHistoryRow,
  SearchHistoryRow,
  SessionHistoryRow,
} from "@/components/chat/session-history-row"
import {
  groupRows,
  itemSnippet,
  SESSION_HISTORY_ROW_HEIGHT,
  SESSION_HISTORY_SEARCH_ROW_HEIGHT,
} from "@/components/chat/session-history-rows"
import { Button } from "@/components/ui/button"
import { Sheet, SheetContent, SheetTitle } from "@/components/ui/sheet"
import { useWorkspaceShell } from "@/components/workspace-shell"
import { useIsHistorySheet } from "@/hooks/use-mobile"
import { useSessionHistory } from "@/hooks/use-session-history"
import { chatAtom } from "@/store/chat"

const pendingSessionIdAtom = selectAtom(
  chatAtom,
  (state) => state.pendingSessionId,
)

interface SessionHistoryMenuProps {
  open: boolean
  activeSessionId: string
  onOpenChange: (open: boolean) => void
  onSwitchSession: (sessionId: string, title: string) => void
  onDeletedActiveSession: () => void
  onNewChatInProject: (projectId: string) => void
  onNewChat: () => void
}

export const SessionHistoryMenu = memo(function SessionHistoryMenu({
  open,
  activeSessionId,
  onOpenChange,
  onSwitchSession,
  onDeletedActiveSession,
  onNewChatInProject,
  onNewChat,
}: SessionHistoryMenuProps) {
  const { t } = useTranslation()
  const pendingSessionId = useAtomValue(pendingSessionIdAtom)
  const { chatHistorySlot, chatRailCollapsed, isChat } = useWorkspaceShell()
  const {
    projects,
    groups,
    collapsed: collapsedProjects,
    projectsLoading,
    projectsError,
    deleteError,
    archived,
    setArchived: onArchivedChange,
    refresh: onRefresh,
    loadMore,
    retryGroup,
    toggleProject: onToggleProject,
    handleDeleteSession: onDeleteSession,
    handleUpdateSession: onUpdateSession,
    createChatProject: onCreateProject,
    updateChatProject: onUpdateProject,
    deleteChatProject: onDeleteProject,
  } = useSessionHistory({ onDeletedActiveSession })
  const [deleteTarget, setDeleteTarget] = useState<SessionSummary | null>(null)
  const [renameTarget, setRenameTarget] = useState<SessionSummary | null>(null)
  const [renameValue, setRenameValue] = useState("")
  const [projectSettings, setProjectSettings] = useState<
    ChatProject | null | undefined
  >(undefined)
  const [projectDeleteTarget, setProjectDeleteTarget] =
    useState<ChatProject | null>(null)
  const [projectDeletePending, setProjectDeletePending] = useState(false)
  const [projectDeleteError, setProjectDeleteError] = useState("")
  const [query, setQuery] = useState("")
  const [searchResults, setSearchResults] = useState<SessionSearchResult[]>([])
  const [isSearching, setIsSearching] = useState(false)
  const [searchError, setSearchError] = useState(false)
  const isHistorySheet = useIsHistorySheet()
  const [scrollElement, setScrollElement] = useState<HTMLElement | null>(null)
  const visible = isHistorySheet
    ? open
    : isChat && !chatRailCollapsed && chatHistorySlot !== null
  const treePositions = useRef<
    Record<string, { offset: number; key?: string; inset: number }>
  >({})
  const searchPosition = useRef({ query: "", offset: 0 })
  const treeView = archived ? "archived" : "active"
  const normalizedQuery = query.trim()
  const rows = useMemo(
    () =>
      normalizedQuery
        ? []
        : groupRows(
            projects,
            groups,
            collapsedProjects,
            t("chat.uncategorized"),
          ),
    [collapsedProjects, groups, normalizedQuery, projects, t],
  )
  const itemCount = normalizedQuery ? searchResults.length : rows.length

  useEffect(() => {
    if (!normalizedQuery) {
      setSearchResults([])
      setIsSearching(false)
      setSearchError(false)
      return
    }
    let cancelled = false
    const controller = new AbortController()
    setIsSearching(true)
    setSearchResults([])
    setSearchError(false)
    const timer = window.setTimeout(() => {
      void searchSessions(normalizedQuery, archived, 30, controller.signal)
        .then((results) => {
          if (!cancelled) setSearchResults(results)
        })
        .catch((error) => {
          if (error instanceof DOMException && error.name === "AbortError")
            return
          console.error("Failed to search chat history:", error)
          if (!cancelled) setSearchError(true)
        })
        .finally(() => {
          if (!cancelled) setIsSearching(false)
        })
    }, 220)
    return () => {
      cancelled = true
      controller.abort()
      window.clearTimeout(timer)
    }
  }, [archived, normalizedQuery])

  const getItemKey = useCallback(
    (index: number) =>
      normalizedQuery
        ? `search:${searchResults[index]?.id ?? index}`
        : (rows[index]?.key ?? index),
    [normalizedQuery, rows, searchResults],
  )
  const virtualizer = useVirtualizer({
    count: itemCount,
    getScrollElement: () => scrollElement,
    estimateSize: () =>
      normalizedQuery
        ? SESSION_HISTORY_SEARCH_ROW_HEIGHT
        : SESSION_HISTORY_ROW_HEIGHT,
    getItemKey,
    overscan: 6,
    enabled: visible || (isHistorySheet && scrollElement !== null),
  })
  const virtualRows = virtualizer.getVirtualItems()

  useLayoutEffect(() => {
    const element = scrollElement
    if (!visible || !element) return
    const position = treePositions.current[treeView]
    const anchorIndex = position?.key
      ? rows.findIndex((row) => row.key === position.key)
      : -1
    const searchKey = `${treeView}:${normalizedQuery}`
    const offset = normalizedQuery
      ? searchPosition.current.query === searchKey
        ? searchPosition.current.offset
        : 0
      : position && anchorIndex >= 0
        ? anchorIndex * SESSION_HISTORY_ROW_HEIGHT + position.inset
        : (position?.offset ?? 0)
    if (Math.abs(element.scrollTop - offset) > 1) element.scrollTop = offset
  }, [normalizedQuery, rows, scrollElement, treeView, visible])

  useEffect(() => {
    if (!visible || normalizedQuery) return
    const groupsToLoad = new Set<string>()
    for (const virtualRow of virtualRows) {
      const row = rows[virtualRow.index]
      if (row?.kind !== "session") continue
      const group = groups[row.groupKey]
      if (!group?.hasMore || group.isLoading || group.loadError) continue
      if (row.groupIndex >= group.items.length - 4)
        groupsToLoad.add(row.groupKey)
    }
    for (const key of groupsToLoad) loadMore(key)
  }, [groups, loadMore, normalizedQuery, rows, virtualRows, visible])

  const openRename = (session: SessionSummary) => {
    setRenameTarget(session)
    setRenameValue(session.title)
  }

  const saveRename = () => {
    if (!renameTarget) return
    const title = renameValue.trim()
    if (!title) return
    void onUpdateSession(renameTarget.id, { title })
    setRenameTarget(null)
  }

  const confirmProjectDelete = async () => {
    if (!projectDeleteTarget || projectDeletePending) return
    setProjectDeletePending(true)
    setProjectDeleteError("")
    try {
      await onDeleteProject(projectDeleteTarget.id)
      setProjectDeleteTarget(null)
    } catch (error) {
      setProjectDeleteError(
        error instanceof Error ? error.message : String(error),
      )
    } finally {
      setProjectDeletePending(false)
    }
  }

  const content = (
    <div className="flex h-full min-h-0 flex-col gap-2 p-2 pt-2">
      <Button
        type="button"
        variant="ghost"
        className="h-10 justify-start rounded-lg px-3 text-sm"
        onClick={onNewChat}
      >
        <IconPlus className="size-4" />
        {t("chat.newChat")}
      </Button>
      <div className="flex items-center justify-between gap-1 px-2">
        <h2 className="text-muted-foreground text-xs font-medium">
          {t("chat.history")}
        </h2>
        <div className="flex items-center gap-0.5">
          <Button
            type="button"
            variant="ghost"
            size="icon-sm"
            className="text-muted-foreground hover:text-foreground size-8"
            onClick={() => setProjectSettings(null)}
            aria-label={t("chat.newProject")}
          >
            <IconFolderPlus className="size-3.5" />
          </Button>
          <Button
            type="button"
            variant="ghost"
            size="icon-sm"
            className="text-muted-foreground hover:text-foreground size-8"
            onClick={() => {
              setQuery("")
              onArchivedChange(!archived)
            }}
            aria-label={
              archived ? t("chat.showActiveChats") : t("chat.showArchivedChats")
            }
          >
            {archived ? (
              <IconArchiveOff className="size-3.5" />
            ) : (
              <IconArchive className="size-3.5" />
            )}
          </Button>
        </div>
      </div>
      <label className="bg-muted focus-within:ring-ring/40 flex items-center gap-2 rounded-lg px-3 py-2 focus-within:ring-2">
        <IconSearch className="text-muted-foreground size-4 shrink-0" />
        <input
          className="placeholder:text-muted-foreground w-full min-w-0 bg-transparent text-sm outline-none"
          value={query}
          onChange={(event) => setQuery(event.target.value)}
          placeholder={t("chat.searchAllHistory")}
          aria-label={t("chat.searchAllHistory")}
        />
      </label>
      <nav
        ref={setScrollElement}
        onScroll={(event) => {
          if (!visible) return
          const offset = event.currentTarget.scrollTop
          if (normalizedQuery) {
            searchPosition.current = {
              query: `${treeView}:${normalizedQuery}`,
              offset,
            }
            return
          }
          treePositions.current[treeView] = {
            offset,
            key: rows[Math.floor(offset / SESSION_HISTORY_ROW_HEIGHT)]?.key,
            inset: offset % SESSION_HISTORY_ROW_HEIGHT,
          }
        }}
        aria-label={t("chat.history")}
        className="min-h-0 flex-1 overflow-y-auto [overflow-anchor:none]"
      >
        {deleteError && (
          <p role="alert" className="text-destructive p-2 text-sm">
            {t("chat.deleteSessionFailed")}
          </p>
        )}
        {projectsError && (
          <div
            role="alert"
            className="text-muted-foreground flex items-center justify-between gap-2 px-2 py-2 text-xs"
          >
            <span>{t("chat.projectsLoadFailed")}</span>
            <Button
              type="button"
              variant="ghost"
              size="sm"
              className="h-7 px-2 text-xs"
              onClick={onRefresh}
            >
              {t("chat.historyRetry")}
            </Button>
          </div>
        )}
        {itemCount === 0 &&
          (normalizedQuery ? !isSearching && !searchError : false) && (
            <p className="text-muted-foreground p-2 text-sm">
              {t("chat.noMatchingHistory")}
            </p>
          )}
        {searchError && (
          <p role="alert" className="text-destructive p-2 text-sm">
            {t("chat.searchFailed")}
          </p>
        )}
        <div
          className="relative w-full"
          style={{ height: virtualizer.getTotalSize() }}
        >
          {virtualRows.map((virtualRow) => {
            if (normalizedQuery) {
              const session = searchResults[virtualRow.index]
              if (!session) return null
              return (
                <SearchHistoryRow
                  key={`search:${session.id}`}
                  session={session}
                  activeSessionId={activeSessionId}
                  pendingSessionId={pendingSessionId}
                  snippet={itemSnippet(session)}
                  virtualStart={virtualRow.start}
                  t={t}
                  onSelectSession={(sessionId, title) => {
                    onSwitchSession(sessionId, title)
                    onOpenChange(false)
                  }}
                />
              )
            }

            const row = rows[virtualRow.index]
            if (!row) return null
            if (row.kind === "project-header") {
              return (
                <ProjectHistoryRow
                  key={row.key}
                  row={row}
                  virtualStart={virtualRow.start}
                  onToggleProject={onToggleProject}
                  onNewChatInProject={onNewChatInProject}
                  onOpenSettings={setProjectSettings}
                  onDeleteProject={(project) => {
                    setProjectDeleteError("")
                    setProjectDeleteTarget(project)
                  }}
                  t={t}
                />
              )
            }
            if (row.kind === "group-status") {
              return (
                <GroupStatusHistoryRow
                  key={row.key}
                  row={row}
                  virtualStart={virtualRow.start}
                  onRetry={retryGroup}
                  t={t}
                />
              )
            }
            return (
              <SessionHistoryRow
                key={row.key}
                row={row}
                projects={projects}
                activeSessionId={activeSessionId}
                pendingSessionId={pendingSessionId}
                virtualStart={virtualRow.start}
                onSelectSession={(sessionId, title) => {
                  onSwitchSession(sessionId, title)
                  onOpenChange(false)
                }}
                onRename={openRename}
                onUpdateSession={onUpdateSession}
                onDelete={setDeleteTarget}
                t={t}
              />
            )
          })}
        </div>
        {isSearching && (
          <p role="status" className="text-muted-foreground px-2 py-3 text-xs">
            {t("chat.searchingHistory")}
          </p>
        )}
        {projectsLoading && projects.length === 0 && (
          <p role="status" className="text-muted-foreground px-2 py-2 text-xs">
            {t("chat.loadingProjects")}
          </p>
        )}
      </nav>
    </div>
  )

  const desktopPortal =
    !isHistorySheet && chatHistorySlot
      ? createPortal(content, chatHistorySlot)
      : null

  return (
    <>
      {desktopPortal}
      <Sheet open={isHistorySheet && open} onOpenChange={onOpenChange}>
        <SheetContent
          side="left"
          aria-describedby={undefined}
          className="bg-background w-[280px] gap-0 p-0 pt-1"
        >
          <SheetTitle className="sr-only">{t("chat.history")}</SheetTitle>
          {content}
        </SheetContent>
      </Sheet>

      <SessionHistoryDialogs
        projectSettings={projectSettings}
        setProjectSettings={setProjectSettings}
        onCreateProject={onCreateProject}
        onUpdateProject={onUpdateProject}
        onDeleteProject={onDeleteProject}
        deleteTarget={deleteTarget}
        setDeleteTarget={setDeleteTarget}
        onDeleteSession={onDeleteSession}
        projectDeleteTarget={projectDeleteTarget}
        setProjectDeleteTarget={setProjectDeleteTarget}
        projectDeletePending={projectDeletePending}
        projectDeleteError={projectDeleteError}
        setProjectDeleteError={setProjectDeleteError}
        confirmProjectDelete={confirmProjectDelete}
        renameTarget={renameTarget}
        setRenameTarget={setRenameTarget}
        renameValue={renameValue}
        setRenameValue={setRenameValue}
        saveRename={saveRename}
      />
    </>
  )
})
