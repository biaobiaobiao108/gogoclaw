import { createFileRoute, useNavigate } from "@tanstack/react-router"
import { useEffect } from "react"
import { useTranslation } from "react-i18next"

import { getBots } from "@/api/workbench"

export const Route = createFileRoute("/")({ component: HomeRedirect })

function HomeRedirect() {
  const navigate = useNavigate()
  const { t } = useTranslation()

  useEffect(() => {
    let cancelled = false
    void getBots()
      .then((result) => {
        if (cancelled) return
        const main =
          result.items.find((bot) => bot.role === "main") ?? result.items[0]
        if (main) {
          void navigate({
            to: "/bots/$botId",
            params: { botId: main.id },
            replace: true,
          })
        } else {
          void navigate({ to: "/bots", replace: true })
        }
      })
      .catch(() => {
        if (!cancelled) void navigate({ to: "/bots", replace: true })
      })
    return () => {
      cancelled = true
    }
  }, [navigate])

  return (
    <div role="status" className="flex h-full items-center justify-center p-6">
      <span className="text-muted-foreground text-sm">
        {t("common.loading")}
      </span>
    </div>
  )
}
