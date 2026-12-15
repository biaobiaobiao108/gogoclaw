import {
  IconArchiveRestore,
  IconLoader2,
  IconRefresh,
} from "@tabler/icons-react"
import { Link } from "@tanstack/react-router"
import { useCallback, useEffect, useState } from "react"
import { useTranslation } from "react-i18next"
import { toast } from "sonner"

import { type Bot, getBots, restoreBot } from "@/api/workbench"
import { BotAvatar } from "@/components/bot/bot-avatar"
import { PageHeader } from "@/components/page-header"
import { Button } from "@/components/ui/button"
import { Skeleton } from "@/components/ui/skeleton"
import { useResourceInvalidation } from "@/hooks/use-resource-invalidation"
import { refreshGatewayState } from "@/store/gateway"

export function SettingsArchivedBotsPage() {
  const { t } = useTranslation()
  const [bots, setBots] = useState<Bot[]>([])
  const [loading, setLoading] = useState(true)
  const [failed, setFailed] = useState(false)
  const [restoring, setRestoring] = useState("")

  const load = useCallback(() => {
    setFailed(false)
    setLoading(true)
    void getBots({ archived: true })
      .then((result) => setBots(result.items))
      .catch(() => setFailed(true))
      .finally(() => setLoading(false))
  }, [])

  useEffect(load, [load])
  useResourceInvalidation((resources) => {
    if (resources.some((item) => item.resource === "bot")) {
      load()
    }
  })

  const restore = async (bot: Bot) => {
    setRestoring(bot.id)
    try {
      await restoreBot(bot.id)
      await refreshGatewayState({ force: true })
      toast.success(t("workbench.bot.restored"))
      load()
    } catch (error) {
      toast.error(
        error instanceof Error
          ? error.message
          : t("workbench.bot.restoreFailed"),
      )
      load()
    } finally {
      setRestoring("")
    }
  }

  return (
    <div className="flex h-full min-h-0 flex-col">
      <PageHeader title={t("workbench.bot.archivedBots")}>
        <Button
          size="sm"
          variant="outline"
          onClick={load}
          disabled={loading}
          aria-label={t("sessionManagement.refresh")}
        >
          <IconRefresh className="size-3.5" />
          <span className="hidden sm:inline">
            {t("sessionManagement.refresh")}
          </span>
        </Button>
      </PageHeader>
      <div className="min-h-0 flex-1 overflow-y-auto px-4 py-6 sm:px-6">
        <div className="mx-auto w-full max-w-3xl pb-12">
          {loading ? (
            <div className="space-y-3" aria-busy="true">
              {[0, 1].map((index) => (
                <Skeleton key={index} className="h-16 w-full rounded-xl" />
              ))}
            </div>
          ) : failed ? (
            <div role="alert" className="flex items-center gap-3 text-sm">
              <span>{t("workbench.bot.archivedBotsFailed")}</span>
              <Button size="sm" variant="outline" onClick={load}>
                {t("common.retry")}
              </Button>
            </div>
          ) : bots.length === 0 ? (
            <p className="text-muted-foreground text-sm">
              {t("workbench.bot.archivedBotsEmpty")}
            </p>
          ) : (
            <ul className="border-border divide-border divide-y overflow-hidden rounded-xl border">
              {bots.map((bot) => (
                <li
                  key={bot.id}
                  className="flex flex-col gap-3 px-4 py-3 sm:flex-row sm:items-center"
                >
                  <Link
                    to="/bots/$botId"
                    params={{ botId: bot.id }}
                    className="hover:bg-muted/40 focus-visible:bg-muted/40 -m-2 flex min-w-0 flex-1 items-center gap-3 rounded-lg p-2 outline-none focus-visible:ring-2 focus-visible:ring-[var(--ring)]"
                  >
                    <BotAvatar
                      botId={bot.id}
                      avatar={bot.avatar}
                      name={bot.name}
                      status={bot.status}
                      size="sm"
                    />
                    <span className="min-w-0 flex-1">
                      <span className="block truncate text-sm font-medium">
                        {bot.name}
                      </span>
                      <span className="text-muted-foreground block truncate font-mono text-xs">
                        {bot.id}
                      </span>
                    </span>
                  </Link>
                  <Button
                    size="sm"
                    variant="outline"
                    disabled={restoring === bot.id}
                    onClick={() => void restore(bot)}
                    className="shrink-0 self-start sm:self-auto"
                  >
                    {restoring === bot.id ? (
                      <IconLoader2 className="size-3.5 animate-spin motion-reduce:animate-none" />
                    ) : (
                      <IconArchiveRestore className="size-3.5" />
                    )}
                    {t("workbench.bot.restore")}
                  </Button>
                </li>
              ))}
            </ul>
          )}
        </div>
      </div>
    </div>
  )
}
