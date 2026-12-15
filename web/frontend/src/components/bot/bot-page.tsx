import { IconArrowLeft, IconRefresh } from "@tabler/icons-react"
import { Link } from "@tanstack/react-router"
import { useAtomValue } from "jotai"
import { selectAtom } from "jotai/utils"
import { useCallback, useEffect, useRef, useState } from "react"
import { useTranslation } from "react-i18next"

import { type BotDetail, getBot } from "@/api/workbench"
import { BotAvatar } from "@/components/bot/bot-avatar"
import { BotSettingsSheet } from "@/components/bot/bot-settings-sheet"
import { BotStatusBadge } from "@/components/bot/bot-status"
import { ChatPage } from "@/components/chat/chat-page"
import { PageHeader } from "@/components/page-header"
import { Button } from "@/components/ui/button"
import { Skeleton } from "@/components/ui/skeleton"
import {
  disconnectChat,
  newChatSession,
  resumeChatSession,
} from "@/features/chat/controller"
import { useResourceInvalidation } from "@/hooks/use-resource-invalidation"
import { chatAtom } from "@/store/chat"

const activeAgentIdAtom = selectAtom(chatAtom, (state) => state.activeAgentId)
const hydratedAtom = selectAtom(
  chatAtom,
  (state) => state.hasHydratedActiveSession,
)
const pendingSessionIdAtom = selectAtom(
  chatAtom,
  (state) => state.pendingSessionId,
)

function BotPageHeader({ bot }: { bot?: BotDetail }) {
  const { t } = useTranslation()
  return (
    <PageHeader
      leading={
        <Button variant="ghost" size="icon-sm" asChild>
          <Link to="/bots" aria-label={t("workbench.bot.backToList")}>
            <IconArrowLeft className="size-4" />
          </Link>
        </Button>
      }
      title={bot?.name ?? t("workbench.bots")}
      titleExtra={
        bot ? (
          <div className="flex items-center gap-2">
            <BotAvatar
              botId={bot.id}
              avatar={bot.avatar}
              name={bot.name}
              status={bot.status}
              size="xs"
            />
            <BotStatusBadge status={bot.status} />
          </div>
        ) : undefined
      }
    />
  )
}

function BotPageContent({ botId }: { botId: string }) {
  const { t } = useTranslation()
  const activeAgentId = useAtomValue(activeAgentIdAtom)
  const hasHydrated = useAtomValue(hydratedAtom)
  const pendingSessionId = useAtomValue(pendingSessionIdAtom)
  const [bot, setBot] = useState<BotDetail | null>(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<"notFound" | "failed" | null>(null)
  const [settingsOpen, setSettingsOpen] = useState(false)
  const switchedRef = useRef(false)
  const settingsTriggerRef = useRef<HTMLButtonElement>(null)

  const loadBot = useCallback(
    async (silent = false) => {
      if (!silent) {
        setLoading(true)
        setError(null)
      }
      try {
        const result = await getBot(botId)
        setBot(result)
        setError(null)
      } catch (cause) {
        if (silent) return
        const message = cause instanceof Error ? cause.message : ""
        setError(/not found/i.test(message) ? "notFound" : "failed")
      } finally {
        if (!silent) setLoading(false)
      }
    },
    [botId],
  )

  useEffect(() => {
    void loadBot()
  }, [loadBot])

  useResourceInvalidation((resources) => {
    const target = botId.toLowerCase()
    if (
      resources.some(
        (item) =>
          (item.resource === "bot" &&
            (!item.resource_id || item.resource_id.toLowerCase() === target)) ||
          item.resource === "work" ||
          item.resource === "inbox",
      )
    ) {
      void loadBot(true)
    }
  })

  useEffect(() => {
    if (!bot || !hasHydrated || pendingSessionId) return
    const current = activeAgentId?.toLowerCase()
    if (current === bot.id.toLowerCase()) {
      if (bot.archived) disconnectChat()
      return
    }
    if (switchedRef.current) return
    switchedRef.current = true
    void newChatSession(undefined, bot.id, { connect: !bot.archived })
  }, [activeAgentId, bot, hasHydrated, pendingSessionId])

  const handleSaved = useCallback(
    (updated: BotDetail) => {
      const wasArchived = bot?.archived === true
      setBot(updated)
      if (wasArchived && !updated.archived) {
        void resumeChatSession()
      }
    },
    [bot?.archived],
  )

  if (!bot) {
    return (
      <div className="flex h-full min-h-0 flex-col">
        <BotPageHeader />
        <div className="min-h-0 flex-1 overflow-y-auto p-4 sm:p-6">
          {loading ? (
            <div
              className="mx-auto w-full max-w-3xl space-y-4"
              aria-busy="true"
              aria-label={t("common.loading")}
            >
              <Skeleton className="h-8 w-48 rounded-md" />
              <Skeleton className="h-4 w-full max-w-xl rounded-md" />
              <Skeleton className="h-40 w-full rounded-xl" />
            </div>
          ) : error ? (
            <div
              role="alert"
              className="mx-auto flex w-full max-w-3xl flex-col items-start gap-3"
            >
              <p className="text-sm">
                {error === "notFound"
                  ? t("workbench.bot.notFound")
                  : t("workbench.bot.loadFailed")}
              </p>
              <div className="flex gap-2">
                <Button
                  size="sm"
                  variant="outline"
                  onClick={() => void loadBot()}
                >
                  <IconRefresh className="size-3.5" />
                  {t("common.retry")}
                </Button>
                <Button size="sm" variant="ghost" asChild>
                  <Link to="/bots">{t("workbench.bot.backToList")}</Link>
                </Button>
              </div>
            </div>
          ) : null}
        </div>
      </div>
    )
  }

  const ownsChat = activeAgentId?.toLowerCase() === bot.id.toLowerCase()

  if (!ownsChat) {
    return (
      <div className="chat-surface flex h-full min-h-0 flex-col">
        <BotPageHeader bot={bot} />
        <div className="flex flex-1 items-center justify-center p-6">
          <div
            className="w-full max-w-3xl space-y-3"
            aria-busy="true"
            aria-label={t("common.loading")}
          >
            <Skeleton className="h-4 w-40 rounded-md" />
            <Skeleton className="h-24 w-full rounded-xl" />
          </div>
        </div>
      </div>
    )
  }

  return (
    <>
      <ChatPage
        botId={bot.id}
        bot={bot}
        readOnly={Boolean(bot.archived)}
        onOpenSettings={() => setSettingsOpen(true)}
        settingsTriggerRef={settingsTriggerRef}
      />
      <BotSettingsSheet
        bot={bot}
        open={settingsOpen}
        onOpenChange={setSettingsOpen}
        onSaved={handleSaved}
        returnFocusRef={settingsTriggerRef}
      />
    </>
  )
}

export function BotPage({ botId }: { botId: string }) {
  return <BotPageContent key={botId} botId={botId} />
}
