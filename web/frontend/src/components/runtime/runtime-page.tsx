import {
  IconAlertTriangle,
  IconLoader2,
  IconPlayerPlay,
  IconPower,
  IconRefresh,
} from "@tabler/icons-react"
import { useState } from "react"
import { useTranslation } from "react-i18next"

import { PageHeader } from "@/components/page-header"
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog"
import { Button } from "@/components/ui/button"
import { useGateway } from "@/hooks/use-gateway"
import { cn } from "@/lib/utils"

export function RuntimePage() {
  const { t } = useTranslation()
  const [confirmStop, setConfirmStop] = useState(false)
  const {
    state,
    loading,
    canStart,
    startReason,
    restartRequired,
    start,
    restart,
    stop,
    error,
  } = useGateway()

  const running = state === "running"
  const transitioning =
    loading ||
    state === "starting" ||
    state === "restarting" ||
    state === "stopping"

  const statusLabel = error
    ? error
    : restartRequired
      ? t("header.gateway.restartRequired")
      : running
        ? t("header.gateway.status.running")
        : transitioning
          ? t("header.gateway.status.starting")
          : t("header.gateway.status.stopped")

  const statusTone = error
    ? "text-destructive"
    : restartRequired
      ? "text-warning"
      : running
        ? "text-success"
        : "text-muted-foreground"

  return (
    <div className="flex h-full min-h-0 flex-col">
      <PageHeader title={t("navigation.overview")} />

      <AlertDialog open={confirmStop} onOpenChange={setConfirmStop}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>
              {t("header.gateway.stopDialog.title")}
            </AlertDialogTitle>
            <AlertDialogDescription>
              {t("header.gateway.stopDialog.description")}
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>{t("common.cancel")}</AlertDialogCancel>
            <AlertDialogAction
              className="bg-destructive text-destructive-foreground hover:bg-destructive/90"
              onClick={() => {
                setConfirmStop(false)
                stop()
              }}
            >
              {t("header.gateway.stopDialog.confirm")}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>

      <div className="min-h-0 flex-1 overflow-auto p-4 sm:p-6 lg:p-8">
        <div className="mx-auto w-full max-w-4xl">
          <section className="border-border border-t py-6 first:border-t-0 first:pt-0">
            <div className="grid gap-4 md:grid-cols-[220px_minmax(0,1fr)] md:gap-6">
              <h2 className="text-[15px] leading-[22px] font-semibold">
                {t("navigation.overview")}
              </h2>
              <div>
                <div
                  className={cn(
                    "flex items-center gap-2 text-sm font-medium",
                    statusTone,
                  )}
                >
                  {error || restartRequired ? (
                    <IconAlertTriangle className="size-4" />
                  ) : (
                    <span
                      className="size-2 rounded-full bg-current"
                      aria-hidden="true"
                    />
                  )}
                  <span>{statusLabel}</span>
                </div>
                {!canStart && startReason && (
                  <p className="text-muted-foreground mt-2 text-sm">
                    {startReason}
                  </p>
                )}
                <div className="mt-5 flex flex-wrap gap-2">
                  {running ? (
                    <Button
                      variant="outline"
                      onClick={() => setConfirmStop(true)}
                      disabled={transitioning}
                    >
                      <IconPower className="size-4" />
                      {t("header.gateway.action.stop")}
                    </Button>
                  ) : (
                    <Button
                      onClick={() => void start()}
                      disabled={transitioning || !canStart}
                    >
                      {transitioning ? (
                        <IconLoader2 className="size-4 animate-spin" />
                      ) : (
                        <IconPlayerPlay className="size-4" />
                      )}
                      {t("header.gateway.action.start")}
                    </Button>
                  )}
                  {restartRequired && (
                    <Button
                      variant="outline"
                      onClick={() => void restart()}
                      disabled={transitioning || !canStart}
                    >
                      <IconRefresh className="size-4" />
                      {t("header.gateway.action.restart")}
                    </Button>
                  )}
                </div>
              </div>
            </div>
          </section>
        </div>
      </div>
    </div>
  )
}
