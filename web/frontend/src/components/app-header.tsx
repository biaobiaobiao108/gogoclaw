import {
  IconLoader2,
  IconPlayerPlay,
  IconPower,
  IconRefresh,
} from "@tabler/icons-react"
import { Link } from "@tanstack/react-router"
import { useState } from "react"
import { useTranslation } from "react-i18next"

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
import { SidebarTrigger } from "@/components/ui/sidebar"
import { useGateway } from "@/hooks/use-gateway"
import { cn } from "@/lib/utils"

export function AppHeader() {
  const { t } = useTranslation()
  const {
    state: gwState,
    loading: gwLoading,
    canStart,
    startReason,
    restartRequired,
    start,
    restart,
    stop,
    error: gwError,
  } = useGateway()

  const isRunning = gwState === "running"
  const isStarting = gwState === "starting"
  const isRestarting = gwState === "restarting"
  const isStopping = gwState === "stopping"
  const isStopped = gwState === "stopped" || gwState === "unknown"
  const transitionLabel = isStopping
    ? t("header.gateway.status.stopping")
    : isRestarting
      ? t("header.gateway.status.restarting")
      : isStarting
        ? t("header.gateway.status.starting")
        : undefined
  const startBlockedReason = !canStart ? startReason : undefined
  const gatewayStatusLabel =
    gwError ??
    startBlockedReason ??
    transitionLabel ??
    (isRunning
      ? t("header.gateway.status.running")
      : gwState !== "unknown"
        ? t("chat.notConnected")
        : undefined)

  const [showStopDialog, setShowStopDialog] = useState(false)

  const handleGatewayToggle = () => {
    if (gwLoading || isRestarting || isStopping) {
      return
    }
    if (isRunning) {
      setShowStopDialog(true)
    } else {
      void start()
    }
  }

  const handleGatewayRestart = () => {
    if (gwLoading || isRestarting || !restartRequired || !canStart) return
    void restart()
  }

  const confirmStop = () => {
    setShowStopDialog(false)
    stop()
  }

  return (
    <header className="bg-background/80 supports-backdrop-filter:bg-background/60 border-border/40 sticky top-0 z-50 flex h-12 shrink-0 items-center justify-between gap-2 border-b px-3 backdrop-blur-md">
      <div className="flex min-w-0 items-center gap-2">
        <SidebarTrigger
          className="text-muted-foreground hover:bg-muted hover:text-foreground size-8 md:hidden [&>svg]:size-4"
          aria-label={t("header.toggleSidebar")}
        />
        <div className="flex min-w-0 items-center gap-2">
          <Link
            to="/"
            aria-label={t("header.home")}
            className="-ml-1 flex h-8 shrink-0 items-center gap-2 rounded-md px-1 opacity-95 transition-opacity hover:opacity-100"
          >
            <img className="size-5" src="/public/logo.svg" alt="" />
            <span className="hidden text-sm font-semibold tracking-tight md:inline">
              GoGoClaw
            </span>
          </Link>
          <span
            id="gateway-status"
            role="status"
            className="flex min-w-0 items-center gap-1.5"
          >
            <span
              aria-hidden="true"
              className={cn(
                "size-1.5 shrink-0 rounded-full",
                gwError || gwState === "error"
                  ? "bg-destructive"
                  : !canStart || transitionLabel
                    ? "bg-warning"
                    : isRunning
                      ? "bg-success"
                      : "bg-muted-foreground",
              )}
            />
            <span
              className={cn(
                "max-w-28 truncate text-xs sm:max-w-72",
                gwError || gwState === "error"
                  ? "text-destructive"
                  : "text-muted-foreground",
              )}
            >
              {gatewayStatusLabel}
            </span>
          </span>
        </div>
      </div>

      <AlertDialog open={showStopDialog} onOpenChange={setShowStopDialog}>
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
              onClick={confirmStop}
              className="bg-destructive text-destructive-foreground hover:bg-destructive/90"
            >
              {t("header.gateway.stopDialog.confirm")}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>

      <div className="flex shrink-0 items-center gap-1.5">
        {restartRequired && (
          <Button
            variant="secondary"
            size="icon-sm"
            className="text-warning hover:bg-warning/10 h-8 w-8"
            onClick={handleGatewayRestart}
            disabled={gwLoading || isRestarting || isStopping || !canStart}
            aria-label={`${t("header.gateway.action.restart")}: ${t("header.gateway.restartRequired")}`}
          >
            <IconRefresh className="size-3.5" />
          </Button>
        )}

        {isRunning ? (
          <Button
            variant="outline"
            size="icon-sm"
            className="border-success/30 text-success hover:bg-success/10 h-8 w-8"
            data-tour="gateway-button"
            onClick={handleGatewayToggle}
            disabled={gwLoading}
            aria-label={t("header.gateway.action.stop")}
            aria-describedby={gwError ? "gateway-status" : undefined}
          >
            <IconPower className="h-3.5 w-3.5" />
          </Button>
        ) : (
          <Button
            variant={
              isStarting || isRestarting || isStopping
                ? "secondary"
                : !canStart
                  ? "outline"
                  : "default"
            }
            size="sm"
            aria-label={
              !canStart && startReason
                ? `${t("header.gateway.action.start")}: ${startReason}`
                : t("header.gateway.action.start")
            }
            aria-describedby={gwError ? "gateway-status" : undefined}
            data-tour="gateway-button"
            className={`h-8 gap-1.5 px-2.5 text-xs font-medium ${
              isStopped
                ? "bg-primary text-primary-foreground hover:bg-primary/90"
                : ""
            } ${!canStart ? "border-warning/50 bg-warning/5 text-warning hover:bg-warning/10" : ""}`}
            onClick={handleGatewayToggle}
            disabled={gwLoading || isStarting || isRestarting || isStopping}
          >
            {gwLoading || isStarting || isRestarting || isStopping ? (
              <IconLoader2 className="h-3.5 w-3.5 animate-spin motion-reduce:animate-none" />
            ) : (
              <IconPlayerPlay className="h-3.5 w-3.5" />
            )}
            <span className="hidden sm:inline">
              {transitionLabel ?? t("header.gateway.action.start")}
            </span>
          </Button>
        )}
      </div>
    </header>
  )
}
