import {
  IconActivity,
  IconAdjustmentsHorizontal,
  IconAtom,
  IconChartBar,
  IconListDetails,
  IconMessageCircle,
  IconMessages,
  IconPlugConnected,
  IconPlus,
  IconSearch,
  IconSparkles,
  IconSun,
  IconTools,
  IconUserCircle,
} from "@tabler/icons-react"
import { useQuery } from "@tanstack/react-query"
import { useNavigate } from "@tanstack/react-router"
import type { ComponentType } from "react"
import {
  useCallback,
  useDeferredValue,
  useEffect,
  useMemo,
  useState,
} from "react"
import { useTranslation } from "react-i18next"

import {
  getSessions,
  searchSessions,
  type SessionSearchResult,
} from "@/api/sessions"
import {
  Command,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
  CommandShortcut,
} from "@/components/ui/command"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogTitle,
} from "@/components/ui/dialog"
import { useTheme } from "@/hooks/use-theme"

type PaletteIcon = ComponentType<{ className?: string }>

interface PaletteEntry {
  id: string
  label: string
  keywords?: string
  icon: PaletteIcon
  shortcut?: string
  run: () => void
}

function commandModifier() {
  if (typeof navigator === "undefined") return "Ctrl"
  return /mac|iphone|ipad/i.test(`${navigator.platform} ${navigator.userAgent}`)
    ? "⌘"
    : "Ctrl"
}

export function CommandPalette({
  open,
  onOpenChange,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { toggleTheme } = useTheme()
  const [query, setQuery] = useState("")
  const deferredQuery = useDeferredValue(query.trim())
  const normalizedQuery = query.trim().toLowerCase()
  const modifier = commandModifier()

  useEffect(() => {
    if (!open) setQuery("")
  }, [open])

  const sessionsQuery = useQuery({
    queryKey: ["command-palette", "sessions", deferredQuery],
    queryFn: ({ signal }) =>
      deferredQuery
        ? searchSessions(deferredQuery, false, 8, signal)
        : getSessions(undefined, 8, false, undefined, signal).then(
            (page) => page.items,
          ),
    enabled: open,
    staleTime: 10_000,
  })

  const runAndClose = useCallback(
    (run: () => void) => {
      onOpenChange(false)
      run()
    },
    [onOpenChange],
  )

  const pages = useMemo<PaletteEntry[]>(() => {
    const go = (run: () => void) => () => runAndClose(run)
    return [
      {
        id: "chat",
        label: t("navigation.chat"),
        icon: IconMessageCircle,
        run: go(() => void navigate({ to: "/chat" })),
      },
      {
        id: "sessions",
        label: t("navigation.sessions"),
        icon: IconMessages,
        run: go(() => void navigate({ to: "/sessions" })),
      },
      {
        id: "runtime",
        label: t("navigation.runOverview"),
        keywords: t("navigation.runs"),
        icon: IconActivity,
        run: go(() => void navigate({ to: "/runtime" })),
      },
      {
        id: "logs",
        label: t("navigation.logs"),
        icon: IconListDetails,
        run: go(() => void navigate({ to: "/logs" })),
      },
      {
        id: "usage",
        label: t("navigation.usage"),
        icon: IconChartBar,
        run: go(() => void navigate({ to: "/usage" })),
      },
      {
        id: "tools",
        label: t("navigation.tools"),
        keywords: t("navigation.capabilities"),
        icon: IconTools,
        run: go(() => void navigate({ to: "/agent/tools" })),
      },
      {
        id: "skills",
        label: t("navigation.skills"),
        icon: IconSparkles,
        run: go(() => void navigate({ to: "/agent/skills" })),
      },
      {
        id: "hub",
        label: t("navigation.hub"),
        icon: IconSearch,
        run: go(() => void navigate({ to: "/agent/hub" })),
      },
      {
        id: "settings",
        label: t("navigation.general"),
        keywords: t("navigation.settings"),
        icon: IconUserCircle,
        run: go(() => void navigate({ to: "/settings" })),
      },
      {
        id: "models",
        label: t("navigation.models"),
        keywords: t("navigation.settings"),
        icon: IconAtom,
        run: go(() => void navigate({ to: "/models" })),
      },
      {
        id: "channels",
        label: t("navigation.channels"),
        keywords: t("navigation.settings"),
        icon: IconPlugConnected,
        run: go(() => void navigate({ to: "/channels" })),
      },
      {
        id: "config",
        label: t("navigation.system_config"),
        keywords: t("navigation.settings"),
        icon: IconAdjustmentsHorizontal,
        run: go(() => void navigate({ to: "/config" })),
      },
    ]
  }, [navigate, runAndClose, t])

  const actions = useMemo<PaletteEntry[]>(() => {
    const newChatShortcut = modifier === "⌘" ? "⇧⌘O" : "Ctrl Shift O"
    return [
      {
        id: "new-chat",
        label: t("commandPalette.newChat"),
        icon: IconPlus,
        shortcut: newChatShortcut,
        run: () => {
          onOpenChange(false)
          void (async () => {
            await navigate({ to: "/chat" })
            const { newChatSession } =
              await import("@/features/chat/controller-session")
            await newChatSession()
          })()
        },
      },
      {
        id: "toggle-theme",
        label: t("commandPalette.toggleTheme"),
        icon: IconSun,
        run: () => runAndClose(toggleTheme),
      },
    ]
  }, [modifier, navigate, onOpenChange, runAndClose, t, toggleTheme])

  const filterEntries = (entries: PaletteEntry[]) =>
    normalizedQuery
      ? entries.filter((entry) =>
          `${entry.label} ${entry.keywords ?? ""}`
            .toLowerCase()
            .includes(normalizedQuery),
        )
      : entries

  const visiblePages = filterEntries(pages)
  const visibleActions = filterEntries(actions)
  const sessionResults = sessionsQuery.data ?? []

  const openSession = (session: SessionSearchResult) => {
    onOpenChange(false)
    void (async () => {
      await navigate({ to: "/chat", search: { session: session.id } })
      const { switchChatSession } =
        await import("@/features/chat/controller-session")
      await switchChatSession(session.id, session.title)
    })()
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent
        showCloseButton={false}
        className="gap-0 overflow-hidden p-0 sm:max-w-lg"
      >
        <DialogTitle className="sr-only">
          {t("commandPalette.title")}
        </DialogTitle>
        <DialogDescription className="sr-only">
          {t("commandPalette.description")}
        </DialogDescription>
        <Command shouldFilter={false} onValueChange={setQuery}>
          <CommandInput
            value={query}
            onValueChange={setQuery}
            placeholder={t("commandPalette.placeholder")}
            aria-label={t("commandPalette.placeholder")}
          />
          <CommandList className="max-h-[min(60vh,420px)] p-1">
            {visiblePages.length > 0 && (
              <CommandGroup heading={t("commandPalette.pages")}>
                {visiblePages.map((entry) => (
                  <PaletteRow key={entry.id} entry={entry} />
                ))}
              </CommandGroup>
            )}

            {visibleActions.length > 0 && (
              <CommandGroup heading={t("commandPalette.actions")}>
                {visibleActions.map((entry) => (
                  <PaletteRow key={entry.id} entry={entry} />
                ))}
              </CommandGroup>
            )}

            <CommandGroup heading={t("commandPalette.sessions")}>
              {sessionsQuery.isLoading ? (
                <CommandItem disabled value="sessions-loading">
                  {t("commandPalette.loadingSessions")}
                </CommandItem>
              ) : sessionsQuery.error ? (
                <CommandItem disabled value="sessions-error">
                  {t("commandPalette.sessionLoadError")}
                </CommandItem>
              ) : sessionResults.length > 0 ? (
                sessionResults.map((session) => (
                  <CommandItem
                    key={session.id}
                    value={`session:${session.id}`}
                    onSelect={() => openSession(session)}
                  >
                    <IconMessageCircle className="size-4 opacity-70" />
                    <div className="min-w-0 flex-1">
                      <p className="truncate text-sm">
                        {session.title || session.preview || session.id}
                      </p>
                      <p className="text-muted-foreground truncate text-xs">
                        {session.project_name || session.preview || session.id}
                      </p>
                    </div>
                  </CommandItem>
                ))
              ) : (
                <CommandItem disabled value="sessions-empty">
                  {t("commandPalette.noSessions")}
                </CommandItem>
              )}
            </CommandGroup>

            {visiblePages.length === 0 &&
              visibleActions.length === 0 &&
              !sessionsQuery.isLoading &&
              sessionResults.length === 0 && (
                <div className="text-muted-foreground py-6 text-center text-sm">
                  {t("commandPalette.noResults")}
                </div>
              )}
          </CommandList>
        </Command>
      </DialogContent>
    </Dialog>
  )
}

function PaletteRow({ entry }: { entry: PaletteEntry }) {
  const Icon = entry.icon
  return (
    <CommandItem value={entry.id} onSelect={entry.run}>
      <Icon className="size-4 opacity-75" />
      <span className="truncate">{entry.label}</span>
      {entry.shortcut && <CommandShortcut>{entry.shortcut}</CommandShortcut>}
    </CommandItem>
  )
}
