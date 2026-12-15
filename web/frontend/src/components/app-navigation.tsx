import {
  IconActivity,
  IconAdjustmentsHorizontal,
  IconAtom,
  IconChartBar,
  IconListDetails,
  IconMessages,
  IconPlugConnected,
  IconPlus,
  IconSearch,
  IconSettings,
  IconSparkles,
  IconTools,
  IconUserCircle,
} from "@tabler/icons-react"
import { Link, useNavigate, useRouterState } from "@tanstack/react-router"
import { useTranslation } from "react-i18next"

import { Button } from "@/components/ui/button"
import { newChatSession } from "@/features/chat/controller-session"
import { useGateway } from "@/hooks/use-gateway"
import { cn } from "@/lib/utils"

const primaryItems = [
  { to: "/sessions", label: "navigation.sessions", icon: IconMessages },
  { to: "/runtime", label: "navigation.runs", icon: IconActivity },
] as const

const settingsItems = [
  { to: "/settings", label: "navigation.general", icon: IconUserCircle },
  { to: "/models", label: "navigation.models", icon: IconAtom },
  {
    to: "/channels",
    label: "navigation.channels_group",
    icon: IconPlugConnected,
  },
  { to: "/agent/tools", label: "navigation.tools", icon: IconTools },
  { to: "/agent/skills", label: "navigation.skills", icon: IconSparkles },
  { to: "/agent/hub", label: "navigation.hub", icon: IconSearch },
  {
    to: "/config",
    label: "navigation.config",
    icon: IconAdjustmentsHorizontal,
  },
] as const

const runtimeItems = [
  { to: "/runtime", label: "navigation.overview", icon: IconActivity },
  { to: "/logs", label: "navigation.logs", icon: IconListDetails },
  { to: "/usage", label: "navigation.usage", icon: IconChartBar },
] as const

function isSettingsPath(path: string) {
  return (
    path === "/settings" ||
    path === "/config" ||
    path.startsWith("/config/") ||
    path === "/models" ||
    path === "/channels" ||
    path.startsWith("/channels/") ||
    path === "/agent" ||
    path.startsWith("/agent/")
  )
}

function isRuntimePath(path: string) {
  return path === "/runtime" || path === "/logs" || path === "/usage"
}

function itemActive(path: string, to: string) {
  if (to === "/runtime") return isRuntimePath(path)
  if (to === "/settings") return isSettingsPath(path)
  if (to === "/channels")
    return path === "/channels" || path.startsWith("/channels/")
  if (to === "/agent/tools") return path === "/agent" || path === "/agent/tools"
  return path === to || path.startsWith(`${to}/`)
}

function SidebarLink({
  to,
  label,
  icon: Icon,
  path,
  className,
}: {
  to: string
  label: string
  icon: typeof IconMessages
  path: string
  className?: string
}) {
  const { t } = useTranslation()
  const active = itemActive(path, to)

  return (
    <Link
      to={to}
      aria-current={active ? "page" : undefined}
      className={cn(
        "flex h-10 items-center gap-3 rounded-lg px-3 text-sm transition-[color,background-color] duration-[var(--motion-state)]",
        active
          ? "bg-secondary text-foreground font-medium"
          : "text-foreground/82 hover:bg-secondary/70 hover:text-foreground",
        className,
      )}
    >
      <Icon className="size-[18px]" stroke={1.7} aria-hidden="true" />
      <span className="truncate">{t(label)}</span>
    </Link>
  )
}

export function AppNavigation() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const path = useRouterState({ select: (state) => state.location.pathname })
  const { state, restartRequired } = useGateway()
  const needsAttention =
    restartRequired || state === "stopped" || state === "error"

  return (
    <>
      <aside className="app-rail" aria-label={t("navigation.chat")}>
        <Link
          to="/chat"
          className="mb-4 flex h-10 items-center gap-2.5 px-2 text-[17px] font-semibold"
        >
          <img className="size-7" src="/public/logo.svg" alt="" />
          <span>GoGoClaw</span>
        </Link>

        <Button
          type="button"
          variant="ghost"
          className="mb-4 h-10 justify-start rounded-lg px-3"
          onClick={() => {
            void newChatSession()
            void navigate({ to: "/chat" })
          }}
        >
          <IconPlus className="size-4" />
          {t("chat.newChat")}
        </Button>

        <nav className="flex flex-col gap-1" aria-label={t("navigation.chat")}>
          {primaryItems.map((item) => (
            <SidebarLink key={item.to} {...item} path={path} />
          ))}
        </nav>

        <div className="flex-1" />

        {needsAttention && (
          <Link
            to="/runtime"
            className="border-border bg-card text-muted-foreground mb-3 flex items-center gap-2 rounded-lg border px-3 py-2 text-xs"
          >
            <span
              className="bg-signal size-2 shrink-0 rounded-full"
              aria-hidden="true"
            />
            {t("header.gateway.status.stopped")}
          </Link>
        )}

        <nav className="border-border border-t pt-3">
          <SidebarLink
            to="/settings"
            label="navigation.settings"
            icon={IconSettings}
            path={path}
          />
        </nav>
      </aside>

      <nav className="app-mobile-nav" aria-label={t("navigation.chat")}>
        <SidebarLink
          to="/sessions"
          label="navigation.sessions"
          icon={IconMessages}
          path={path}
        />
        <SidebarLink
          to="/runtime"
          label="navigation.runs"
          icon={IconActivity}
          path={path}
        />
        <SidebarLink
          to="/settings"
          label="navigation.settings"
          icon={IconSettings}
          path={path}
        />
      </nav>
    </>
  )
}

function ContextLink({
  to,
  label,
  icon: Icon,
  path,
}: {
  to: string
  label: string
  icon: typeof IconMessages
  path: string
}) {
  const { t } = useTranslation()
  const active = itemActive(path, to)

  return (
    <Link
      to={to}
      aria-current={active ? "page" : undefined}
      className={cn(
        "flex h-9 shrink-0 items-center gap-2 rounded-lg px-3 text-sm transition-colors",
        active
          ? "bg-secondary text-foreground font-medium"
          : "text-muted-foreground hover:bg-secondary/60 hover:text-foreground",
      )}
    >
      <Icon className="size-4" stroke={1.7} aria-hidden="true" />
      <span className="whitespace-nowrap">{t(label)}</span>
    </Link>
  )
}

export function ContextNavigation() {
  const { t } = useTranslation()
  const path = useRouterState({ select: (state) => state.location.pathname })
  const settings = isSettingsPath(path)
  const runtime = isRuntimePath(path)

  if (!settings && !runtime) return null
  const items = settings ? settingsItems : runtimeItems

  return (
    <aside
      className="context-navigation"
      aria-label={settings ? t("navigation.settings") : t("navigation.runs")}
    >
      <nav className="flex gap-1 overflow-x-auto">
        {items.map((item) => (
          <ContextLink key={item.to} {...item} path={path} />
        ))}
      </nav>
    </aside>
  )
}
