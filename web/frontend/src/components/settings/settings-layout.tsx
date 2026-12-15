import {
  IconAdjustments,
  IconArchive,
  IconAtom,
  IconChartBar,
  IconListDetails,
  IconMessages,
  IconPlug,
  IconSearch,
  IconSettings,
  IconSparkles,
  IconTools,
} from "@tabler/icons-react"
import { Link, Outlet, useRouterState } from "@tanstack/react-router"
import type { ComponentType } from "react"
import { useTranslation } from "react-i18next"

import { cn } from "@/lib/utils"

type SettingsPath =
  | "/settings"
  | "/settings/config"
  | "/settings/models"
  | "/settings/channels"
  | "/settings/hub"
  | "/settings/skills"
  | "/settings/tools"
  | "/settings/logs"
  | "/settings/usage"
  | "/settings/sessions"
  | "/settings/bots"

interface SettingsNavItem {
  to: SettingsPath
  labelKey: string
  icon: ComponentType<{ className?: string }>
}

interface SettingsNavGroup {
  key: string
  labelKey: string
  items: SettingsNavItem[]
}

const NAV_GROUPS: SettingsNavGroup[] = [
  {
    key: "general",
    labelKey: "settings.nav.groupGeneral",
    items: [
      {
        to: "/settings",
        labelKey: "settings.nav.general",
        icon: IconAdjustments,
      },
      {
        to: "/settings/config",
        labelKey: "settings.nav.config",
        icon: IconSettings,
      },
    ],
  },
  {
    key: "connections",
    labelKey: "settings.nav.groupConnections",
    items: [
      {
        to: "/settings/models",
        labelKey: "settings.nav.models",
        icon: IconAtom,
      },
      {
        to: "/settings/channels",
        labelKey: "settings.nav.channels",
        icon: IconPlug,
      },
    ],
  },
  {
    key: "capabilities",
    labelKey: "settings.nav.groupCapabilities",
    items: [
      {
        to: "/settings/hub",
        labelKey: "settings.nav.hub",
        icon: IconSearch,
      },
      {
        to: "/settings/skills",
        labelKey: "settings.nav.skills",
        icon: IconSparkles,
      },
      {
        to: "/settings/tools",
        labelKey: "settings.nav.tools",
        icon: IconTools,
      },
    ],
  },
  {
    key: "operations",
    labelKey: "settings.nav.groupOperations",
    items: [
      {
        to: "/settings/logs",
        labelKey: "settings.nav.logs",
        icon: IconListDetails,
      },
      {
        to: "/settings/usage",
        labelKey: "settings.nav.usage",
        icon: IconChartBar,
      },
      {
        to: "/settings/sessions",
        labelKey: "settings.nav.sessions",
        icon: IconMessages,
      },
      {
        to: "/settings/bots",
        labelKey: "settings.nav.bots",
        icon: IconArchive,
      },
    ],
  },
]

function isNavItemActive(pathname: string, item: SettingsNavItem): boolean {
  if (item.to === "/settings") {
    return pathname === "/settings" || pathname === "/settings/"
  }
  if (item.to === "/settings/config") {
    return pathname === "/settings/config" || pathname === "/settings/raw"
  }
  return pathname === item.to || pathname.startsWith(`${item.to}/`)
}

export function SettingsLayout() {
  const { t } = useTranslation()
  const pathname = useRouterState({
    select: (state) => state.location.pathname,
  })

  return (
    <div className="flex h-full min-h-0 flex-col lg:flex-row">
      <nav
        aria-label={t("settings.nav.label")}
        className="border-border bg-background/60 shrink-0 border-b lg:w-52 lg:border-r lg:border-b-0"
      >
        <ul className="flex gap-1 overflow-x-auto p-2 lg:flex-col lg:gap-0 lg:overflow-visible lg:p-3">
          {NAV_GROUPS.map((group) => (
            <li key={group.key} className="contents lg:block">
              <p className="text-muted-foreground hidden px-2 pt-2 pb-1 text-[11px] font-medium lg:block">
                {t(group.labelKey)}
              </p>
              <ul className="flex gap-1 lg:flex-col lg:gap-0.5">
                {group.items.map((item) => {
                  const active = isNavItemActive(pathname, item)
                  const Icon = item.icon
                  return (
                    <li key={item.to} className="shrink-0">
                      <Link
                        to={item.to}
                        aria-current={active ? "page" : undefined}
                        className={cn(
                          "flex h-8 items-center gap-2 rounded-lg px-2.5 text-sm whitespace-nowrap transition-colors duration-[var(--motion-state)] outline-none focus-visible:ring-2 focus-visible:ring-[var(--ring)]",
                          active
                            ? "bg-primary/10 text-foreground font-medium"
                            : "text-muted-foreground hover:bg-muted hover:text-foreground",
                        )}
                      >
                        <Icon
                          className={cn(
                            "size-4 shrink-0",
                            active ? "text-primary" : "opacity-70",
                          )}
                        />
                        <span>{t(item.labelKey)}</span>
                      </Link>
                    </li>
                  )
                })}
              </ul>
            </li>
          ))}
        </ul>
      </nav>
      <div className="min-h-0 min-w-0 flex-1 overflow-hidden">
        <Outlet />
      </div>
    </div>
  )
}
