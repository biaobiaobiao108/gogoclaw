import { IconCheck } from "@tabler/icons-react"
import { useNavigate } from "@tanstack/react-router"
import { useCallback, useEffect, useState } from "react"
import { useTranslation } from "react-i18next"
import { toast } from "sonner"

import {
  actOnInboxItem,
  getInbox,
  type InboxItem,
  markInboxRead,
} from "@/api/workbench"
import { PageHeader } from "@/components/page-header"
import { Button } from "@/components/ui/button"
import { switchChatSession } from "@/features/chat/controller"
import { useResourceInvalidation } from "@/hooks/use-resource-invalidation"

const kindKeys: Record<InboxItem["kind"], string> = {
  conversation: "workbench.kind.conversation",
  approval: "workbench.kind.approval",
  work: "workbench.kind.work",
  interruption: "workbench.kind.interruption",
  channel_failure: "workbench.kind.channel_failure",
}

const titleKeys: Partial<Record<InboxItem["kind"], string>> = {
  approval: "workbench.item.approval",
  work: "workbench.item.work",
  interruption: "workbench.item.interruption",
  channel_failure: "workbench.item.channel_failure",
}

export function InboxPage() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const [items, setItems] = useState<InboxItem[]>([])
  const [error, setError] = useState(false)
  const [pending, setPending] = useState("")

  const load = useCallback(() => {
    setError(false)
    void getInbox()
      .then(setItems)
      .catch(() => setError(true))
  }, [])
  useEffect(load, [load])
  useResourceInvalidation((resources) => {
    if (
      resources.some(
        (item) =>
          item.resource === "inbox" ||
          item.resource === "work" ||
          item.resource === "session",
      )
    ) {
      load()
    }
  })

  const markRead = async (item: InboxItem) => {
    try {
      await markInboxRead([{ id: item.id, version: item.version }])
      setItems((current) =>
        current.map((entry) =>
          entry.id === item.id ? { ...entry, read: true } : entry,
        ),
      )
    } catch {
      toast.error(t("workbench.inboxChanged"))
      load()
    }
  }

  const act = async (item: InboxItem, action: string) => {
    setPending(item.id + ":" + action)
    try {
      await actOnInboxItem(item, action)
      load()
    } catch {
      toast.error(t("workbench.actionFailed"))
      load()
    } finally {
      setPending("")
    }
  }

  const openItem = async (item: InboxItem) => {
    const target = item.session_id || item.session_key
    if (!target) return
    setPending(item.id + ":open")
    try {
      await switchChatSession(target)
      await navigate({ to: "/chat" })
    } catch {
      toast.error(t("workbench.openFailed"))
    } finally {
      setPending("")
    }
  }

  const actionLabel = (item: InboxItem, action: string) => {
    if (item.kind === "interruption") {
      if (action === "resume") return t("workbench.action.resumeReply")
      if (action === "stop") return t("workbench.action.stopReply")
    }
    if (item.kind === "work") {
      if (action === "retry") return t("workbench.action.retryWork")
      if (action === "resume") return t("workbench.action.resumeWork")
      if (action === "cancel") return t("workbench.action.cancelWork")
      if (action === "pause") return t("workbench.action.pauseWork")
    }
    return t(`workbench.action.${action}` as const, {
      defaultValue: action,
    })
  }

  return (
    <div className="mx-auto w-full max-w-4xl p-4 sm:p-6">
      <PageHeader title={t("workbench.inbox")} />
      {error ? (
        <div className="mt-4 flex items-center gap-3 text-sm">
          <span>{t("workbench.inboxFailed")}</span>
          <Button size="sm" variant="outline" onClick={load}>
            {t("common.retry")}
          </Button>
        </div>
      ) : items.length === 0 ? (
        <p className="text-muted-foreground mt-4 text-sm">
          {t("workbench.inboxEmpty")}
        </p>
      ) : (
        <ul className="divide-border mt-3 divide-y">
          {items.map((item) => {
            const titleKey = titleKeys[item.kind]
            const title = titleKey ? t(titleKey) : item.title
            const detail =
              item.detail ||
              (item.kind === "conversation" && item.message_count
                ? t("workbench.messageCount", { count: item.message_count })
                : "")
            return (
              <li
                key={item.id}
                className={`flex flex-col gap-3 py-4 sm:flex-row sm:items-start sm:justify-between sm:gap-6 ${
                  item.read ? "opacity-60" : ""
                }`}
              >
                <div className="min-w-0">
                  <div className="text-sm font-medium break-words">{title}</div>
                  {detail ? (
                    <p className="text-muted-foreground mt-1 line-clamp-2 text-sm break-words">
                      {detail}
                    </p>
                  ) : null}
                  {item.error ? (
                    <p className="text-destructive mt-1 text-xs break-words">
                      {item.error}
                    </p>
                  ) : null}
                  <div className="text-muted-foreground mt-2 text-xs break-all">
                    {t(kindKeys[item.kind])} · {item.session_key}
                  </div>
                </div>
                <div className="flex flex-wrap gap-1 sm:flex-none sm:justify-end">
                  {item.session_id || item.session_key ? (
                    <Button
                      size="sm"
                      variant="ghost"
                      disabled={Boolean(pending)}
                      onClick={() => void openItem(item)}
                    >
                      {t("workbench.action.open")}
                    </Button>
                  ) : null}
                  {(item.actions ?? [])
                    .filter(
                      (action) => action !== "open" && action !== "inspect",
                    )
                    .map((action) => (
                      <Button
                        key={action}
                        size="sm"
                        variant={
                          action === "cancel" || action === "stop"
                            ? "ghost"
                            : "outline"
                        }
                        disabled={Boolean(pending)}
                        onClick={() => void act(item, action)}
                      >
                        {actionLabel(item, action)}
                      </Button>
                    ))}
                  <Button
                    size="sm"
                    variant="ghost"
                    disabled={item.read || Boolean(pending)}
                    aria-label={t("workbench.markRead")}
                    onClick={() => void markRead(item)}
                  >
                    <IconCheck className="size-4" />
                    {t("workbench.markRead")}
                  </Button>
                </div>
              </li>
            )
          })}
        </ul>
      )}
    </div>
  )
}
