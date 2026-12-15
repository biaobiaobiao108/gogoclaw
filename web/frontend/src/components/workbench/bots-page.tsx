import { IconArchive, IconPlus, IconRefresh } from "@tabler/icons-react"
import { Link } from "@tanstack/react-router"
import { useCallback, useEffect, useState } from "react"
import { useTranslation } from "react-i18next"

import { type Bot, getBots } from "@/api/workbench"
import { BotAvatar } from "@/components/bot/bot-avatar"
import { BotStatusBadge } from "@/components/bot/bot-status"
import { PageHeader } from "@/components/page-header"
import { Button } from "@/components/ui/button"
import { Skeleton } from "@/components/ui/skeleton"
import { useResourceInvalidation } from "@/hooks/use-resource-invalidation"

function BotRow({ bot }: { bot: Bot }) {
  const { t } = useTranslation()
  return (
    <li>
      <Link
        to="/bots/$botId"
        params={{ botId: bot.id }}
        className="hover:bg-muted/60 focus-visible:ring-ring group flex items-start gap-3 rounded-xl px-3 py-3 transition-colors duration-[var(--motion-state)] outline-none focus-visible:ring-2"
      >
        <BotAvatar
          botId={bot.id}
          avatar={bot.avatar}
          name={bot.name}
          status={bot.status}
          size="md"
        />
        <div className="min-w-0 flex-1">
          <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
            <span className="text-sm font-semibold">{bot.name}</span>
            <span className="text-muted-foreground text-xs">
              {bot.role === "main"
                ? t("workbench.mainBot")
                : t("workbench.internalBot")}
            </span>
            <BotStatusBadge status={bot.status} />
          </div>
          {bot.description ? (
            <p className="text-muted-foreground mt-1 line-clamp-2 text-sm break-words">
              {bot.description}
            </p>
          ) : null}
          <div className="text-muted-foreground mt-2 flex flex-wrap gap-x-3 gap-y-1 text-xs">
            {bot.role === "main" && bot.channels && bot.channels.length > 0 ? (
              <span>
                {t("workbench.channels", {
                  channels: bot.channels.join(", "),
                })}
              </span>
            ) : null}
            {bot.working > 0 ? (
              <span>
                {t("workbench.statusCount.running", { count: bot.working })}
              </span>
            ) : null}
            {bot.waiting > 0 ? (
              <span>
                {t("workbench.statusCount.waiting", { count: bot.waiting })}
              </span>
            ) : null}
            {bot.failed > 0 ? (
              <span className="text-destructive">
                {t("workbench.statusCount.failed", { count: bot.failed })}
              </span>
            ) : null}
            {!bot.model_available ? (
              <span>{t("workbench.bot.modelUnavailable")}</span>
            ) : null}
          </div>
        </div>
      </Link>
    </li>
  )
}

export function BotsPage() {
  const { t } = useTranslation()
  const [bots, setBots] = useState<Bot[]>([])
  const [loading, setLoading] = useState(true)
  const [failed, setFailed] = useState(false)

  const load = useCallback((silent = false) => {
    if (!silent) {
      setFailed(false)
      setLoading(true)
    }
    void getBots()
      .then((result) => {
        setBots(result.items)
        setFailed(false)
      })
      .catch(() => {
        if (!silent) setFailed(true)
      })
      .finally(() => {
        if (!silent) setLoading(false)
      })
  }, [])

  useEffect(() => {
    load()
  }, [load])
  useResourceInvalidation((resources) => {
    if (
      resources.some((item) =>
        ["bot", "work", "inbox", "session"].includes(item.resource),
      )
    ) {
      load(true)
    }
  })

  const mainBots = bots.filter((bot) => bot.role === "main")
  const internalBots = bots.filter((bot) => bot.role === "internal")

  return (
    <div className="flex h-full min-h-0 flex-col">
      <PageHeader title={t("navigation.all_bots")}>
        <Button asChild size="sm">
          <Link to="/bots/new">
            <IconPlus className="size-4" />
            {t("workbench.bot.new")}
          </Link>
        </Button>
      </PageHeader>
      <div className="min-h-0 flex-1 overflow-y-auto px-4 py-4 sm:px-6">
        <div className="mx-auto w-full max-w-4xl">
          {failed ? (
            <div className="flex items-center gap-3 text-sm">
              <span>{t("workbench.botsFailed")}</span>
              <Button size="sm" variant="outline" onClick={() => load()}>
                <IconRefresh className="size-3.5" />
                {t("common.retry")}
              </Button>
            </div>
          ) : loading ? (
            <div className="space-y-3 py-2" aria-busy="true">
              {[0, 1, 2].map((index) => (
                <div key={index} className="flex items-center gap-3 py-2">
                  <Skeleton className="size-10 rounded-xl" />
                  <div className="flex-1 space-y-2">
                    <Skeleton className="h-4 w-40 rounded-md" />
                    <Skeleton className="h-3 w-64 max-w-full rounded-md" />
                  </div>
                </div>
              ))}
            </div>
          ) : bots.length === 0 ? (
            <div className="py-8">
              <p className="text-sm">{t("workbench.bot.empty")}</p>
              <Button asChild className="mt-3" size="sm">
                <Link to="/bots/new">{t("workbench.bot.create")}</Link>
              </Button>
            </div>
          ) : (
            <div className="space-y-8">
              {mainBots.length > 0 ? (
                <section>
                  <h2 className="text-muted-foreground px-3 pb-1 text-xs font-medium">
                    {t("workbench.bot.mainSection")}
                  </h2>
                  <ul className="space-y-1">
                    {mainBots.map((bot) => (
                      <BotRow key={bot.id} bot={bot} />
                    ))}
                  </ul>
                </section>
              ) : null}
              <section>
                <h2 className="text-muted-foreground px-3 pb-1 text-xs font-medium">
                  {t("workbench.bot.internalSection")}
                </h2>
                {internalBots.length === 0 ? (
                  <p className="text-muted-foreground px-3 py-3 text-sm">
                    {t("workbench.bot.noInternal")}
                  </p>
                ) : (
                  <ul className="space-y-1">
                    {internalBots.map((bot) => (
                      <BotRow key={bot.id} bot={bot} />
                    ))}
                  </ul>
                )}
              </section>
              <div className="px-3">
                <Button variant="ghost" size="sm" asChild>
                  <Link to="/settings/bots">
                    <IconArchive className="size-4" />
                    {t("workbench.bot.manageArchived")}
                  </Link>
                </Button>
              </div>
            </div>
          )}
        </div>
      </div>
    </div>
  )
}
