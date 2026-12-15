import {
  IconInbox,
  IconPlus,
  IconRobot,
  IconSettings,
} from "@tabler/icons-react"
import { Link, useRouterState } from "@tanstack/react-router"
import { useCallback, useEffect, useMemo, useRef, useState } from "react"
import { useTranslation } from "react-i18next"

import { type Bot, getBots, getInbox } from "@/api/workbench"
import { BotAvatar } from "@/components/bot/bot-avatar"
import { BotStatusBadge } from "@/components/bot/bot-status"
import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarGroup,
  SidebarGroupContent,
  SidebarGroupLabel,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  useSidebar,
} from "@/components/ui/sidebar"
import { useResourceInvalidation } from "@/hooks/use-resource-invalidation"
import { cn } from "@/lib/utils"

function isActivePath(pathname: string, url: string, exact = false) {
  if (exact) return pathname === url || pathname === `${url}/`
  return pathname === url || pathname.startsWith(`${url}/`)
}

function BotRosterRow({
  bot,
  active,
  onNavigate,
}: {
  bot: Bot
  active: boolean
  onNavigate: () => void
}) {
  const { t } = useTranslation()
  const counts: string[] = []
  if (bot.working > 0) {
    counts.push(t("workbench.statusCount.running", { count: bot.working }))
  }
  if (bot.waiting > 0) {
    counts.push(t("workbench.statusCount.waiting", { count: bot.waiting }))
  }
  if (bot.failed > 0) {
    counts.push(t("workbench.statusCount.failed", { count: bot.failed }))
  }

  return (
    <Link
      to="/bots/$botId"
      params={{ botId: bot.id }}
      onClick={onNavigate}
      aria-current={active ? "page" : undefined}
      className={cn(
        "group flex w-full items-center gap-2 rounded-lg px-2 py-1.5 text-left transition-colors duration-[var(--motion-state)] outline-none focus-visible:ring-2 focus-visible:ring-[var(--ring)]",
        active
          ? "bg-sidebar-accent text-sidebar-accent-foreground font-medium"
          : "text-sidebar-foreground/85 hover:bg-sidebar-accent/70",
      )}
    >
      <BotAvatar
        botId={bot.id}
        avatar={bot.avatar}
        name={bot.name}
        status={bot.status}
        size="xs"
      />
      <span className="min-w-0 flex-1">
        <span className="flex min-w-0 items-center gap-1.5">
          <span className="min-w-0 flex-1 truncate text-sm">{bot.name}</span>
          {bot.status !== "idle" ? (
            <BotStatusBadge
              status={bot.status}
              className="shrink-0 text-[11px]"
            />
          ) : null}
        </span>
        {counts.length > 0 ? (
          <span className="text-muted-foreground mt-0.5 block truncate text-[11px] leading-4">
            {counts.join(" · ")}
          </span>
        ) : null}
      </span>
    </Link>
  )
}

export function AppSidebar({ ...props }: React.ComponentProps<typeof Sidebar>) {
  const routerState = useRouterState()
  const { t } = useTranslation()
  const { isMobile, setOpenMobile } = useSidebar()
  const currentPath = routerState.location.pathname
  const [bots, setBots] = useState<Bot[]>([])
  const [botsLoaded, setBotsLoaded] = useState(false)
  const [botsFailed, setBotsFailed] = useState(false)
  const [unreadCount, setUnreadCount] = useState(0)
  const botsRequest = useRef(0)
  const inboxRequest = useRef(0)

  const loadBots = useCallback(() => {
    const request = ++botsRequest.current
    void getBots()
      .then((result) => {
        if (request !== botsRequest.current) return
        setBots(result.items)
        setBotsFailed(false)
      })
      .catch(() => {
        if (request !== botsRequest.current) return
        setBotsFailed(true)
      })
      .finally(() => {
        if (request === botsRequest.current) setBotsLoaded(true)
      })
  }, [])

  const loadUnread = useCallback(() => {
    const request = ++inboxRequest.current
    void getInbox()
      .then((items) => {
        if (request !== inboxRequest.current) return
        setUnreadCount(items.filter((item) => !item.read).length)
      })
      .catch(() => {
        // The inbox page exposes load failures; the badge stays unchanged.
      })
  }, [])

  useEffect(() => {
    loadBots()
    loadUnread()
  }, [loadBots, loadUnread])

  useResourceInvalidation((resources) => {
    if (
      resources.some((item) =>
        ["bot", "work", "inbox", "session"].includes(item.resource),
      )
    ) {
      loadBots()
    }
    if (
      resources.some((item) =>
        ["inbox", "work", "session", "bot"].includes(item.resource),
      )
    ) {
      loadUnread()
    }
  })

  const orderedBots = useMemo(() => {
    return [...bots].sort((left, right) => {
      if (left.role === right.role) return 0
      return left.role === "main" ? -1 : 1
    })
  }, [bots])

  const closeMobileNav = useCallback(() => {
    if (isMobile) setOpenMobile(false)
  }, [isMobile, setOpenMobile])

  const inboxActive = isActivePath(currentPath, "/inbox")
  const botsActive = currentPath === "/bots" || currentPath === "/bots/"
  const newBotActive = currentPath === "/bots/new"
  const settingsActive = isActivePath(currentPath, "/settings")

  return (
    <Sidebar {...props} className="border-sidebar-border border-r pt-3">
      <SidebarContent>
        <SidebarGroup className="px-2 py-0">
          <SidebarGroupContent>
            <SidebarMenu>
              <SidebarMenuItem>
                <SidebarMenuButton
                  asChild
                  isActive={inboxActive}
                  onClick={closeMobileNav}
                  className={cn(
                    "h-9 px-2.5",
                    inboxActive
                      ? "bg-sidebar-accent text-sidebar-accent-foreground font-medium"
                      : "text-sidebar-foreground/85 hover:bg-sidebar-accent/70",
                  )}
                >
                  <Link to="/inbox">
                    <IconInbox className="size-4" />
                    <span className="flex-1">{t("navigation.inbox")}</span>
                    {unreadCount > 0 ? (
                      <>
                        <span className="sr-only">
                          {t("navigation.inboxUnread", {
                            count: unreadCount,
                          })}
                        </span>
                        <span
                          aria-hidden="true"
                          className="bg-primary/12 text-primary inline-flex h-5 min-w-5 items-center justify-center rounded-full px-1.5 text-[11px] font-medium tabular-nums"
                        >
                          {unreadCount > 99 ? "99+" : unreadCount}
                        </span>
                      </>
                    ) : null}
                  </Link>
                </SidebarMenuButton>
              </SidebarMenuItem>
            </SidebarMenu>
          </SidebarGroupContent>
        </SidebarGroup>

        <SidebarGroup className="px-2 py-0">
          <SidebarGroupLabel className="text-muted-foreground px-2 text-[11px] font-medium">
            {t("workbench.bots")}
          </SidebarGroupLabel>
          <SidebarGroupContent>
            <SidebarMenu className="gap-0.5">
              <SidebarMenuItem>
                <SidebarMenuButton
                  asChild
                  isActive={botsActive}
                  onClick={closeMobileNav}
                  className={cn(
                    "h-8 px-2.5",
                    botsActive
                      ? "bg-sidebar-accent text-sidebar-accent-foreground font-medium"
                      : "text-sidebar-foreground/85 hover:bg-sidebar-accent/70",
                  )}
                >
                  <Link to="/bots">
                    <IconRobot className="size-4" />
                    <span>{t("navigation.all_bots")}</span>
                  </Link>
                </SidebarMenuButton>
              </SidebarMenuItem>

              {!botsLoaded ? (
                <li className="space-y-1 px-2 py-1" aria-hidden="true">
                  <div className="bg-sidebar-accent/60 h-7 rounded-lg" />
                  <div className="bg-sidebar-accent/60 h-7 rounded-lg" />
                </li>
              ) : botsFailed && orderedBots.length === 0 ? (
                <li className="text-muted-foreground px-2 py-1.5 text-xs">
                  <span>{t("workbench.botsFailed")}</span>{" "}
                  <button
                    type="button"
                    className="text-foreground underline underline-offset-2"
                    onClick={loadBots}
                  >
                    {t("common.retry")}
                  </button>
                </li>
              ) : (
                orderedBots.map((bot) => (
                  <li key={bot.id}>
                    <BotRosterRow
                      bot={bot}
                      active={
                        currentPath === `/bots/${encodeURIComponent(bot.id)}`
                      }
                      onNavigate={closeMobileNav}
                    />
                  </li>
                ))
              )}

              <SidebarMenuItem>
                <SidebarMenuButton
                  asChild
                  isActive={newBotActive}
                  onClick={closeMobileNav}
                  className={cn(
                    "h-8 px-2.5",
                    newBotActive
                      ? "bg-sidebar-accent text-sidebar-accent-foreground font-medium"
                      : "text-sidebar-foreground/85 hover:bg-sidebar-accent/70",
                  )}
                >
                  <Link to="/bots/new">
                    <IconPlus className="size-4" />
                    <span>{t("workbench.bot.new")}</span>
                  </Link>
                </SidebarMenuButton>
              </SidebarMenuItem>
            </SidebarMenu>
          </SidebarGroupContent>
        </SidebarGroup>
      </SidebarContent>

      <SidebarFooter className="border-sidebar-border border-t p-2">
        <SidebarMenu>
          <SidebarMenuItem>
            <SidebarMenuButton
              asChild
              isActive={settingsActive}
              data-tour="settings-nav"
              onClick={closeMobileNav}
              className={cn(
                "h-9 px-2.5",
                settingsActive
                  ? "bg-sidebar-accent text-sidebar-accent-foreground font-medium"
                  : "text-sidebar-foreground/85 hover:bg-sidebar-accent/70",
              )}
            >
              <Link to="/settings">
                <IconSettings className="size-4" />
                <span>{t("navigation.settings")}</span>
              </Link>
            </SidebarMenuButton>
          </SidebarMenuItem>
        </SidebarMenu>
      </SidebarFooter>
    </Sidebar>
  )
}
