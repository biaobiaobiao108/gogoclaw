import {
  IconActivity,
  IconAdjustmentsHorizontal,
  IconAtom,
  IconChartBar,
  IconListDetails,
  IconMessageCircle,
  IconMessages,
  IconPlugConnected,
  IconSearch,
  IconSettings,
  IconSparkles,
  IconTools,
  IconUserCircle,
} from "@tabler/icons-react"
import { Link, useRouterState } from "@tanstack/react-router"
import type { ComponentType } from "react"
import { Fragment } from "react"
import { useTranslation } from "react-i18next"

import {
  isPrimaryRouteActive,
  isSecondaryRouteActive,
  secondaryItemsForSection,
  sectionForPath,
  type WorkspaceSection,
} from "@/components/navigation-model"
import { useWorkspaceShell } from "@/components/workspace-shell"
import { cn } from "@/lib/utils"

type NavIcon = ComponentType<{ className?: string; stroke?: number }>

interface RailItem {
  to: string
  labelKey: string
  icon: NavIcon
  section?: WorkspaceSection
}

interface SecondaryItem {
  to: string
  labelKey: string
  icon: NavIcon
}

const primaryItems: readonly RailItem[] = [
  {
    to: "/chat",
    labelKey: "navigation.chat",
    icon: IconMessageCircle,
  },
  {
    to: "/sessions",
    labelKey: "navigation.sessions",
    icon: IconMessages,
  },
  {
    to: "/runtime",
    labelKey: "navigation.runs",
    icon: IconActivity,
    section: "runs",
  },
  {
    to: "/agent/tools",
    labelKey: "navigation.capabilities",
    icon: IconTools,
    section: "capabilities",
  },
  {
    to: "/settings",
    labelKey: "navigation.settings",
    icon: IconSettings,
    section: "settings",
  },
]

const secondaryMeta: Record<string, Omit<SecondaryItem, "to">> = {
  "/runtime": {
    labelKey: "navigation.overview",
    icon: IconActivity,
  },
  "/logs": {
    labelKey: "navigation.logs",
    icon: IconListDetails,
  },
  "/usage": {
    labelKey: "navigation.usage",
    icon: IconChartBar,
  },
  "/agent/tools": {
    labelKey: "navigation.tools",
    icon: IconTools,
  },
  "/agent/skills": {
    labelKey: "navigation.skills",
    icon: IconSparkles,
  },
  "/agent/hub": {
    labelKey: "navigation.hub",
    icon: IconSearch,
  },
  "/settings": {
    labelKey: "navigation.general",
    icon: IconUserCircle,
  },
  "/models": {
    labelKey: "navigation.models",
    icon: IconAtom,
  },
  "/channels": {
    labelKey: "navigation.channels",
    icon: IconPlugConnected,
  },
  "/config": {
    labelKey: "navigation.system",
    icon: IconAdjustmentsHorizontal,
  },
}

function secondaryItemsFor(section: WorkspaceSection): SecondaryItem[] {
  return secondaryItemsForSection(section)
    .map((item) => {
      const meta = secondaryMeta[item.to]
      return meta ? { to: item.to, ...meta } : null
    })
    .filter((item): item is SecondaryItem => item !== null)
}

function RailLink({
  to,
  labelKey,
  icon: Icon,
  active,
}: {
  to: string
  labelKey: string
  icon: NavIcon
  active: boolean
}) {
  const { t } = useTranslation()

  return (
    <Link
      to={to}
      aria-current={active ? "page" : undefined}
      className={cn(
        "flex h-10 items-center gap-3 rounded-lg px-3 text-sm transition-[color,background-color] duration-[var(--motion-state)] [@media(pointer:coarse)]:min-h-11",
        active
          ? "bg-secondary text-foreground font-medium"
          : "text-muted-foreground hover:bg-secondary/60 hover:text-foreground",
      )}
    >
      <Icon
        className={cn(
          "size-[18px] shrink-0",
          active ? "opacity-100" : "opacity-75",
        )}
        stroke={1.7}
        aria-hidden="true"
      />
      <span className="truncate">{t(labelKey)}</span>
    </Link>
  )
}

function RailSubLink({
  to,
  labelKey,
  icon: Icon,
  active,
}: {
  to: string
  labelKey: string
  icon: NavIcon
  active: boolean
}) {
  const { t } = useTranslation()

  return (
    <Link
      to={to}
      aria-current={active ? "page" : undefined}
      className={cn(
        "flex h-8 items-center gap-2 rounded-md px-2 text-[13px] transition-colors [@media(pointer:coarse)]:min-h-11",
        active
          ? "bg-secondary text-foreground font-medium"
          : "text-muted-foreground hover:bg-secondary/60 hover:text-foreground",
      )}
    >
      <Icon className="size-3.5 shrink-0" stroke={1.7} aria-hidden="true" />
      <span className="truncate">{t(labelKey)}</span>
    </Link>
  )
}

function SectionLinks({ section }: { section: WorkspaceSection }) {
  const path = useRouterState({ select: (state) => state.location.pathname })

  return (
    <>
      {secondaryItemsFor(section).map((item) => (
        <RailSubLink
          key={item.to}
          to={item.to}
          labelKey={item.labelKey}
          icon={item.icon}
          active={isSecondaryRouteActive(path, item.to)}
        />
      ))}
    </>
  )
}

export function AppNavigation() {
  const { t } = useTranslation()
  const path = useRouterState({ select: (state) => state.location.pathname })
  const { isChat, chatRailCollapsed, setChatHistorySlot, openCommandPalette } =
    useWorkspaceShell()
  const section = sectionForPath(path)
  const hideRail = isChat && chatRailCollapsed
  const shortcut =
    typeof navigator !== "undefined" &&
    /mac|iphone|ipad/i.test(`${navigator.platform} ${navigator.userAgent}`)
      ? "⌘K"
      : "Ctrl K"

  return (
    <>
      {!hideRail && (
        <aside className="app-rail" aria-label={t("navigation.primary_nav")}>
          <Link
            to="/chat"
            className="mb-3 flex h-10 items-center gap-2.5 rounded-lg px-2 text-[17px] font-semibold"
          >
            <img className="size-8" src="/public/logo.svg" alt="" />
            <span>GoGoClaw</span>
          </Link>

          <nav
            className="flex flex-col gap-0.5"
            aria-label={t("navigation.primary_nav")}
          >
            {primaryItems.map((item) => {
              const active = isPrimaryRouteActive(path, item.to)
              return (
                <Fragment key={item.to}>
                  <RailLink
                    to={item.to}
                    labelKey={item.labelKey}
                    icon={item.icon}
                    active={active}
                  />
                  {item.section && item.section === section && (
                    <div
                      className="border-border/70 mt-0.5 mb-1 ml-4 flex flex-col gap-0.5 border-l pl-3"
                      role="group"
                      aria-label={t(item.labelKey)}
                    >
                      <SectionLinks section={item.section} />
                    </div>
                  )}
                </Fragment>
              )
            })}
          </nav>

          {isChat && !chatRailCollapsed ? (
            <div
              ref={setChatHistorySlot}
              className="border-border/70 mt-2 flex min-h-0 flex-1 flex-col border-t pt-1"
            />
          ) : (
            <div className="flex-1" />
          )}

          <div className="border-border/70 mt-2 border-t pt-2">
            <button
              type="button"
              onClick={openCommandPalette}
              className="text-muted-foreground hover:bg-secondary/60 hover:text-foreground flex min-h-10 w-full items-center justify-between gap-2 rounded-lg px-3 text-sm transition-colors [@media(pointer:coarse)]:min-h-11"
            >
              <span className="flex min-w-0 items-center gap-3">
                <IconSearch
                  className="size-[18px] shrink-0 opacity-75"
                  stroke={1.7}
                  aria-hidden="true"
                />
                <span className="truncate">{t("commandPalette.trigger")}</span>
              </span>
              <kbd className="text-muted-foreground shrink-0 font-mono text-[11px]">
                {shortcut}
              </kbd>
            </button>
          </div>
        </aside>
      )}

      <nav className="app-mobile-nav" aria-label={t("navigation.primary_nav")}>
        {primaryItems.map((item) => {
          const active = isPrimaryRouteActive(path, item.to)
          const Icon = item.icon
          return (
            <Link
              key={item.to}
              to={item.to}
              aria-current={active ? "page" : undefined}
              className={cn(
                "flex min-h-14 flex-col items-center justify-center gap-1 rounded-lg px-1 text-[11px] leading-none transition-colors",
                active
                  ? "bg-secondary text-foreground font-medium"
                  : "text-muted-foreground hover:bg-secondary/60 hover:text-foreground",
              )}
            >
              <Icon
                className="size-5 shrink-0"
                stroke={1.7}
                aria-hidden="true"
              />
              <span className="max-w-full truncate">{t(item.labelKey)}</span>
            </Link>
          )
        })}
      </nav>
    </>
  )
}

export function MobileSectionNav() {
  const { t } = useTranslation()
  const path = useRouterState({ select: (state) => state.location.pathname })
  const section = sectionForPath(path)
  if (!section) return null
  const items = secondaryItemsFor(section)

  return (
    <nav
      className="mobile-context-nav"
      aria-label={t("navigation.secondary_nav")}
    >
      {items.map((item) => {
        const active = isSecondaryRouteActive(path, item.to)
        return (
          <Link
            key={item.to}
            to={item.to}
            aria-current={active ? "page" : undefined}
            className={cn(
              "flex h-9 shrink-0 items-center rounded-md px-3 text-xs font-medium transition-colors",
              active
                ? "bg-secondary text-foreground"
                : "text-muted-foreground hover:bg-secondary/60 hover:text-foreground",
            )}
          >
            {t(item.labelKey)}
          </Link>
        )
      })}
    </nav>
  )
}
