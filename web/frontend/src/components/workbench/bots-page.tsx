import { IconMessageCircle } from "@tabler/icons-react"
import { useNavigate } from "@tanstack/react-router"
import { useEffect, useState } from "react"
import { useTranslation } from "react-i18next"

import { type Bot, getBots } from "@/api/workbench"
import { PageHeader } from "@/components/page-header"
import { Button } from "@/components/ui/button"
import { newChatSession } from "@/features/chat/controller"
import { useResourceInvalidation } from "@/hooks/use-resource-invalidation"

const statusKeys: Record<Bot["status"], string> = {
  connected: "workbench.status.connected",
  working: "workbench.status.working",
  waiting: "workbench.status.waiting",
  idle: "workbench.status.idle",
}

export function BotsPage() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const [bots, setBots] = useState<Bot[]>([])
  const [failed, setFailed] = useState(false)

  useEffect(() => {
    load()
  }, [])
  useResourceInvalidation((resources) => {
    if (resources.some((item) => item.resource === "work")) load()
  })

  const load = () => {
    setFailed(false)
    void getBots()
      .then((result) => setBots(result.items))
      .catch(() => setFailed(true))
  }

  const openChat = async (bot: Bot) => {
    await newChatSession(undefined, bot.id)
    await navigate({ to: "/chat" })
  }

  return (
    <div className="mx-auto w-full max-w-4xl p-4 sm:p-6">
      <PageHeader title={t("workbench.bots")} />
      {failed ? (
        <p className="mt-4 text-sm">{t("workbench.botsFailed")}</p>
      ) : (
        <div className="mt-3 divide-y">
          {bots.map((bot) => (
            <section
              key={bot.id}
              className="flex flex-col gap-3 py-4 sm:flex-row sm:items-start sm:justify-between sm:gap-6"
            >
              <div className="min-w-0">
                <h2 className="text-sm font-semibold">{bot.name}</h2>
                <div className="text-muted-foreground mt-1 text-xs">
                  {bot.role === "main"
                    ? t("workbench.mainBot")
                    : t("workbench.internalBot")}{" "}
                  · {t(statusKeys[bot.status])}
                </div>
                {bot.description ? (
                  <p className="mt-2 text-sm">{bot.description}</p>
                ) : null}
                {bot.role === "main" && bot.channels?.length ? (
                  <p className="text-muted-foreground mt-2 text-xs">
                    {t("workbench.channels", {
                      channels: bot.channels.join(", "),
                    })}
                  </p>
                ) : null}
                {bot.role === "internal" &&
                (bot.working > 0 || bot.waiting > 0) ? (
                  <p className="text-muted-foreground mt-2 text-xs">
                    {t("workbench.workCount", {
                      working: bot.working,
                      waiting: bot.waiting,
                    })}
                  </p>
                ) : null}
              </div>
              {bot.role === "internal" ? (
                <Button
                  size="sm"
                  variant="outline"
                  onClick={() => void openChat(bot)}
                >
                  <IconMessageCircle className="size-4" />
                  {t("workbench.chat")}
                </Button>
              ) : null}
            </section>
          ))}
        </div>
      )}
    </div>
  )
}
