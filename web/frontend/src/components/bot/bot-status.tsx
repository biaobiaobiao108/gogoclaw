import { useTranslation } from "react-i18next"

import type { BotStatus } from "@/api/workbench"
import { cn } from "@/lib/utils"

const statusDot: Record<BotStatus, string> = {
  waiting: "bg-warning",
  failed: "bg-destructive",
  running: "bg-accent",
  unavailable: "bg-destructive/70",
  idle: "bg-muted-foreground/60",
}

export function botStatusKey(status: BotStatus) {
  return `workbench.status.${status}` as const
}

export function BotStatusBadge({
  status,
  className,
}: {
  status: BotStatus
  className?: string
}) {
  const { t } = useTranslation()
  return (
    <span
      className={cn(
        "text-muted-foreground inline-flex items-center gap-1.5 text-xs",
        className,
      )}
    >
      <span
        aria-hidden="true"
        className={cn("size-1.5 rounded-full", statusDot[status])}
      />
      {t(botStatusKey(status))}
    </span>
  )
}
