import {
  IconAlertTriangle,
  IconLoader2,
  IconPlayerPlay,
  IconPower,
  IconRefresh,
} from "@tabler/icons-react"
import { useQuery } from "@tanstack/react-query"
import { Link } from "@tanstack/react-router"
import { useState } from "react"
import { useTranslation } from "react-i18next"

import { getGatewayReadiness } from "@/api/gateway"
import { getSystemVersionInfo } from "@/api/system"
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
import { useGatewayLogs } from "@/hooks/use-gateway-logs"
import { cn } from "@/lib/utils"

function RuntimeSection({
  title,
  children,
}: {
  title: string
  children: React.ReactNode
}) {
  return (
    <section className="border-border grid gap-3 border-t py-6 first:border-t-0 first:pt-0 md:grid-cols-[200px_minmax(0,1fr)] md:gap-6">
      <h2 className="text-[15px] leading-[22px] font-semibold">{title}</h2>
      <div className="min-w-0">{children}</div>
    </section>
  )
}

function DetailRow({
  label,
  children,
}: {
  label: string
  children: React.ReactNode
}) {
  return (
    <div className="border-border/60 flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1 border-b py-2 text-sm last:border-b-0">
      <span className="text-muted-foreground">{label}</span>
      <span className="text-foreground min-w-0 text-right break-words">
        {children}
      </span>
    </div>
  )
}

function configStateKey(
  configState: string | undefined,
  restartRequired: boolean,
) {
  if (restartRequired) return "pending"
  if (
    configState === "applied" ||
    configState === "pending" ||
    configState === "failed" ||
    configState === "applying"
  ) {
    return configState
  }
  return "unknown"
}

export function RuntimePage() {
  const { t } = useTranslation()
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
    pid,
    bootDefaultModel,
    configDefaultModel,
  } = useGateway()
  const { logs } = useGatewayLogs()
  const [confirmStop, setConfirmStop] = useState(false)
  const [confirmRestart, setConfirmRestart] = useState(false)

  const running = state === "running"
  const transitioning =
    loading ||
    state === "starting" ||
    state === "restarting" ||
    state === "stopping"

  const readiness = useQuery({
    queryKey: ["gateway", "readiness"],
    queryFn: ({ signal }) => getGatewayReadiness(signal),
    enabled: running,
    refetchInterval: 5000,
    retry: false,
  })
  const versionInfo = useQuery({
    queryKey: ["system", "version"],
    queryFn: getSystemVersionInfo,
    staleTime: 5 * 60 * 1000,
  })

  const statusLabel = error
    ? error
    : restartRequired
      ? t("header.gateway.restartRequired")
      : running
        ? t("header.gateway.status.running")
        : state === "starting"
          ? t("header.gateway.status.starting")
          : state === "restarting"
            ? t("header.gateway.status.restarting")
            : state === "stopping"
              ? t("header.gateway.status.stopping")
              : t("header.gateway.status.stopped")
  const statusTone = error
    ? "text-destructive"
    : restartRequired
      ? "text-warning"
      : running
        ? "text-success"
        : "text-muted-foreground"

  const readinessData = readiness.data
  const readinessLabel = !readinessData
    ? "-"
    : readinessData.status === "ready"
      ? t("runtime.ready")
      : readinessData.status === "not ready"
        ? t("runtime.notReady")
        : t("runtime.unavailable")
  const readinessTone = !readinessData
    ? "text-muted-foreground"
    : readinessData.status === "ready"
      ? "text-success"
      : readinessData.status === "unavailable"
        ? "text-destructive"
        : "text-warning"
  const checks = Object.entries(readinessData?.checks ?? {})
  const recentLogs = logs.slice(-5)

  return (
    <div className="flex h-full min-h-0 flex-col">
      <PageHeader title={t("navigation.runOverview")} />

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

      <AlertDialog open={confirmRestart} onOpenChange={setConfirmRestart}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>{t("runtime.restartTitle")}</AlertDialogTitle>
            <AlertDialogDescription>
              {t("runtime.restartDescription")}
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>{t("common.cancel")}</AlertDialogCancel>
            <AlertDialogAction
              onClick={() => {
                setConfirmRestart(false)
                void restart()
              }}
            >
              {t("runtime.restartConfirm")}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>

      <div className="min-h-0 flex-1 overflow-auto px-4 py-6 sm:px-6 lg:px-8">
        <div className="mx-auto w-full max-w-4xl">
          <RuntimeSection title={t("runtime.gateway")}>
            <div
              className={cn(
                "flex items-center gap-2 text-sm font-medium",
                statusTone,
              )}
            >
              {error || restartRequired ? (
                <IconAlertTriangle
                  className="size-4 shrink-0"
                  aria-hidden="true"
                />
              ) : (
                <span
                  className="size-2 shrink-0 rounded-full bg-current"
                  aria-hidden="true"
                />
              )}
              <span role="status">{statusLabel}</span>
            </div>
            {!canStart && startReason && (
              <p className="text-muted-foreground mt-2 text-sm">
                {startReason}
              </p>
            )}
            {restartRequired && (
              <p className="text-muted-foreground mt-2 text-sm">
                {t("header.gateway.restartRequired")}
              </p>
            )}
            <div className="mt-4 flex flex-wrap gap-2">
              {running ? (
                <>
                  <Button
                    variant="outline"
                    onClick={() => setConfirmStop(true)}
                    disabled={transitioning}
                  >
                    <IconPower className="size-4" aria-hidden="true" />
                    {t("header.gateway.action.stop")}
                  </Button>
                  {canStart && (
                    <Button
                      variant="outline"
                      onClick={() => setConfirmRestart(true)}
                      disabled={transitioning}
                    >
                      <IconRefresh className="size-4" aria-hidden="true" />
                      {t("header.gateway.action.restart")}
                    </Button>
                  )}
                </>
              ) : (
                <Button
                  onClick={() => void start()}
                  disabled={transitioning || !canStart}
                >
                  {transitioning ? (
                    <IconLoader2
                      className="size-4 animate-spin motion-reduce:animate-none"
                      aria-hidden="true"
                    />
                  ) : (
                    <IconPlayerPlay className="size-4" aria-hidden="true" />
                  )}
                  {t("header.gateway.action.start")}
                </Button>
              )}
            </div>
          </RuntimeSection>

          <RuntimeSection title={t("runtime.configuration")}>
            <div className="flex flex-wrap gap-x-6 gap-y-2 text-sm">
              <span
                className={cn(
                  "inline-flex items-center gap-2 font-medium",
                  restartRequired || readinessData?.config_state === "pending"
                    ? "text-warning"
                    : readinessData?.config_state === "applied"
                      ? "text-success"
                      : "text-muted-foreground",
                )}
              >
                <span
                  className="size-2 rounded-full bg-current"
                  aria-hidden="true"
                />
                {t(
                  `recovery.config.${configStateKey(
                    readinessData?.config_state,
                    restartRequired,
                  )}`,
                )}
              </span>
              <span
                className={cn(
                  "inline-flex items-center gap-2 font-medium",
                  readinessTone,
                )}
                role="status"
              >
                {t("runtime.readiness")}: {readinessLabel}
              </span>
            </div>
            {checks.length > 0 ? (
              <div className="mt-3">
                <p className="text-muted-foreground mb-1.5 text-xs font-medium">
                  {t("runtime.checks")}
                </p>
                <ul className="space-y-1">
                  {checks.map(([name, check]) => (
                    <li
                      key={name}
                      className="flex min-w-0 items-baseline gap-2 text-sm"
                    >
                      <span
                        className={cn(
                          "shrink-0 text-xs font-medium",
                          check.status === "ok"
                            ? "text-success"
                            : check.status === "fail"
                              ? "text-destructive"
                              : "text-warning",
                        )}
                      >
                        {t(`runtime.checkStatus.${check.status}`, {
                          defaultValue:
                            check.status === "ok"
                              ? t("runtime.checkStatus.ok")
                              : check.status === "fail"
                                ? t("runtime.checkStatus.fail")
                                : check.status === "warn"
                                  ? t("runtime.checkStatus.warn")
                                  : t("runtime.checkStatus.unknown"),
                        })}
                      </span>
                      <span className="min-w-0 break-words">
                        {check.message || name}
                      </span>
                    </li>
                  ))}
                </ul>
              </div>
            ) : running && readinessData ? (
              <p className="text-muted-foreground mt-3 text-sm">
                {t("runtime.noChecks")}
              </p>
            ) : null}
          </RuntimeSection>

          <RuntimeSection title={t("runtime.details")}>
            {pid !== undefined && (
              <DetailRow label={t("runtime.pid")}>
                <span className="font-mono text-xs">{pid}</span>
              </DetailRow>
            )}
            <DetailRow label={t("runtime.defaultModel")}>
              {configDefaultModel ? (
                <span className="inline-flex flex-wrap items-center justify-end gap-2">
                  <span className="font-mono text-xs">
                    {configDefaultModel}
                  </span>
                  <Button asChild variant="ghost" size="sm">
                    <Link to="/models">{t("runtime.configureModels")}</Link>
                  </Button>
                </span>
              ) : (
                <span className="inline-flex flex-wrap items-center justify-end gap-2">
                  <span className="text-muted-foreground">
                    {t("runtime.noDefaultModel")}
                  </span>
                  <Button asChild variant="ghost" size="sm">
                    <Link to="/models">{t("runtime.configureModels")}</Link>
                  </Button>
                </span>
              )}
            </DetailRow>
            {bootDefaultModel && bootDefaultModel !== configDefaultModel && (
              <DetailRow label={t("runtime.runningModel")}>
                <span className="font-mono text-xs">{bootDefaultModel}</span>
              </DetailRow>
            )}
            {versionInfo.data && (
              <>
                <DetailRow label={t("runtime.version")}>
                  <span className="inline-flex flex-wrap items-center justify-end gap-2 font-mono text-xs">
                    {versionInfo.data.version}
                    {versionInfo.data.git_commit && (
                      <span className="text-muted-foreground">
                        {versionInfo.data.git_commit}
                      </span>
                    )}
                  </span>
                </DetailRow>
                <DetailRow label={t("runtime.build")}>
                  <span className="text-muted-foreground font-mono text-xs">
                    {[versionInfo.data.build_time, versionInfo.data.go_version]
                      .filter(Boolean)
                      .join(" · ")}
                  </span>
                </DetailRow>
              </>
            )}
          </RuntimeSection>

          <RuntimeSection title={t("runtime.recentLogs")}>
            {recentLogs.length > 0 ? (
              <pre className="bg-code-surface text-code-foreground overflow-x-auto rounded-lg p-3 font-mono text-xs leading-5">
                {recentLogs.join("\n")}
              </pre>
            ) : (
              <p className="text-muted-foreground text-sm">
                {t("runtime.noLogs")}
              </p>
            )}
            <div className="mt-3">
              <Button asChild variant="outline" size="sm">
                <Link to="/logs">{t("runtime.viewAllLogs")}</Link>
              </Button>
            </div>
          </RuntimeSection>
        </div>
      </div>
    </div>
  )
}
