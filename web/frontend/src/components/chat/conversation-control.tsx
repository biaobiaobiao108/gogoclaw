import { IconArrowsSplit, IconLoader2 } from "@tabler/icons-react"
import { useCallback, useEffect, useRef, useState } from "react"
import { useTranslation } from "react-i18next"

import {
  actionControlTask,
  attachControlTarget,
  type ControlSession,
  type ControlTask,
  listControlSessions,
  listControlTasks,
  setControlController,
  takeoverControlTask,
} from "@/api/control"
import { Button } from "@/components/ui/button"
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
  SheetTrigger,
} from "@/components/ui/sheet"
import { useResourceInvalidation } from "@/hooks/use-resource-invalidation"

export function ConversationControl({ sessionId }: { sessionId: string }) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  const [sessions, setSessions] = useState<ControlSession[]>([])
  const [tasks, setTasks] = useState<ControlTask[]>([])
  const [targetId, setTargetId] = useState("")
  const [pending, setPending] = useState("")
  const [error, setError] = useState("")
  const refreshSequence = useRef(0)

  const current = sessions.find((session) => session.id === sessionId)
  const refresh = useCallback(async () => {
    const sequence = ++refreshSequence.current
    try {
      const nextSessions = await listControlSessions()
      const key = nextSessions.find((session) => session.id === sessionId)?.key
      if (sequence !== refreshSequence.current) return
      setSessions(nextSessions)
      if (!key) {
        setTasks([])
        return
      }
      const nextTasks = await listControlTasks({ controller: key })
      const targeted = await listControlTasks({ target: key })
      if (sequence !== refreshSequence.current) return
      setTasks(
        [...nextTasks, ...targeted].filter(
          (task, index, all) =>
            all.findIndex((item) => item.id === task.id) === index,
        ),
      )
      setError("")
    } catch (cause) {
      if (sequence !== refreshSequence.current) return
      setError(cause instanceof Error ? cause.message : String(cause))
    }
  }, [sessionId])

  useEffect(() => {
    if (!open) return
    void refresh()
  }, [open, refresh])
  useResourceInvalidation((resources) => {
    if (!open) return
    if (
      resources.some(
        (item) => item.resource === "work" || item.resource === "session",
      )
    ) {
      void refresh()
    }
  })

  const run = async (name: string, action: () => Promise<unknown>) => {
    setPending(name)
    try {
      await action()
      await refresh()
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : String(cause))
    } finally {
      setPending("")
    }
  }

  const availableTargets = sessions.filter(
    (session) => current && session.key !== current.key,
  )
  const sessionByKey = new Map(
    sessions.map((session) => [session.key, session]),
  )
  const stateLabel = (task: ControlTask) =>
    t(`control.state.${task.state}` as const, { defaultValue: task.state })

  return (
    <Sheet open={open} onOpenChange={setOpen}>
      <SheetTrigger asChild>
        <Button
          variant="ghost"
          size="sm"
          className="h-8 gap-2 px-2 text-sm"
          aria-label={t("control.open")}
        >
          <IconArrowsSplit className="size-4" />
          <span className="hidden xl:inline">{t("control.open")}</span>
        </Button>
      </SheetTrigger>
      <SheetContent className="w-full sm:max-w-lg">
        <SheetHeader>
          <SheetTitle>{t("control.title")}</SheetTitle>
          <SheetDescription>{t("control.description")}</SheetDescription>
        </SheetHeader>
        <div className="min-h-0 flex-1 space-y-6 overflow-y-auto px-4 pb-6">
          {error && (
            <p role="alert" className="text-destructive text-sm">
              {error}
            </p>
          )}
          {!current && (
            <p className="text-muted-foreground text-sm">
              {t("control.saveFirst")}
            </p>
          )}
          {current && (
            <section className="space-y-3">
              <div className="flex items-center justify-between gap-3">
                <div>
                  <h3 className="text-sm font-semibold">
                    {t("control.mainBot")}
                  </h3>
                  <p className="text-muted-foreground text-xs">
                    {current.controller
                      ? t("control.isMain")
                      : t("control.chooseMain")}
                  </p>
                </div>
                {!current.controller && (
                  <Button
                    size="sm"
                    disabled={Boolean(pending)}
                    onClick={() =>
                      void run("controller", () =>
                        setControlController(current.key),
                      )
                    }
                  >
                    {pending === "controller" && (
                      <IconLoader2 className="size-4 animate-spin motion-reduce:animate-none" />
                    )}
                    {t("control.useAsMain")}
                  </Button>
                )}
              </div>
              {current.controller && (
                <div className="flex items-end gap-2">
                  <label className="min-w-0 flex-1 text-xs">
                    <span className="mb-1 block">{t("control.target")}</span>
                    <select
                      value={targetId}
                      onChange={(event) => setTargetId(event.target.value)}
                      className="bg-background border-input h-9 w-full rounded-md border px-2 text-sm"
                    >
                      <option value="">{t("control.chooseTarget")}</option>
                      {availableTargets.map((session) => (
                        <option key={session.key} value={session.key}>
                          {session.title}
                        </option>
                      ))}
                    </select>
                  </label>
                  <Button
                    variant="outline"
                    disabled={!targetId || Boolean(pending)}
                    onClick={() =>
                      void run("attach", () => {
                        if (!targetId) return Promise.resolve()
                        return attachControlTarget(current.key, targetId)
                      })
                    }
                  >
                    {t("control.attach")}
                  </Button>
                </div>
              )}
            </section>
          )}
          <section aria-label={t("control.tasks")} className="space-y-2">
            <h3 className="text-sm font-semibold">{t("control.tasks")}</h3>
            {tasks.length === 0 ? (
              <p className="text-muted-foreground text-sm">
                {t("control.empty")}
              </p>
            ) : (
              tasks.map((task) => {
                const isController = task.controller === current?.key
                const other = sessionByKey.get(
                  isController ? task.target : task.controller,
                )
                return (
                  <article
                    key={task.id}
                    className="border-border rounded-md border p-3"
                  >
                    <div className="flex items-start justify-between gap-3">
                      <div className="min-w-0">
                        <p className="truncate text-sm font-medium">
                          {other?.title ?? t("control.conversation")}
                        </p>
                        <p className="text-muted-foreground text-xs">
                          {isController
                            ? t("control.submitted")
                            : t("control.delegated")}
                        </p>
                        {(task.executor || task.bot) && (
                          <p className="text-muted-foreground text-xs">
                            {t("control.executor", {
                              bot: task.executor || task.bot,
                            })}
                          </p>
                        )}
                      </div>
                      <span className="bg-muted shrink-0 rounded-sm px-1.5 py-0.5 text-xs">
                        {stateLabel(task)}
                      </span>
                    </div>
                    <p className="mt-2 line-clamp-3 text-sm">
                      {task.instruction}
                    </p>
                    {task.result && (
                      <details className="mt-2 text-sm">
                        <summary className="cursor-pointer text-xs font-medium">
                          {t("control.result")}
                        </summary>
                        <p className="mt-2 whitespace-pre-wrap">
                          {task.result}
                        </p>
                      </details>
                    )}
                    {task.error && (
                      <p role="alert" className="text-destructive mt-2 text-xs">
                        {task.error}
                      </p>
                    )}
                    <div className="mt-3 flex flex-wrap gap-2">
                      {isController && task.state === "queued" && (
                        <Button
                          size="sm"
                          variant="outline"
                          disabled={Boolean(pending)}
                          onClick={() =>
                            void run(task.id, () =>
                              actionControlTask(task, "pause"),
                            )
                          }
                        >
                          {t("control.pause")}
                        </Button>
                      )}
                      {isController && task.state === "paused" && (
                        <Button
                          size="sm"
                          variant="outline"
                          disabled={Boolean(pending)}
                          onClick={() =>
                            void run(task.id, () =>
                              actionControlTask(task, "resume"),
                            )
                          }
                        >
                          {t("control.resume")}
                        </Button>
                      )}
                      {isController &&
                        (task.state === "failed" ||
                          task.state === "waiting_user") && (
                          <Button
                            size="sm"
                            variant="outline"
                            disabled={Boolean(pending)}
                            onClick={() =>
                              void run(task.id, () =>
                                actionControlTask(task, "retry"),
                              )
                            }
                          >
                            {t("control.retry")}
                          </Button>
                        )}
                      {!task.revoked &&
                        !["completed", "failed", "stopped"].includes(
                          task.state,
                        ) && (
                          <Button
                            size="sm"
                            variant="ghost"
                            disabled={Boolean(pending)}
                            onClick={() =>
                              void run(task.id, () =>
                                actionControlTask(task, "cancel"),
                              )
                            }
                          >
                            {t("control.cancelWork")}
                          </Button>
                        )}
                      {!isController &&
                        !task.revoked &&
                        !["completed", "failed", "stopped"].includes(
                          task.state,
                        ) && (
                          <Button
                            size="sm"
                            variant="outline"
                            disabled={Boolean(pending)}
                            onClick={() =>
                              void run(task.id, () => takeoverControlTask(task))
                            }
                          >
                            {t("control.takeoverWork")}
                          </Button>
                        )}
                    </div>
                  </article>
                )
              })
            )}
          </section>
        </div>
      </SheetContent>
    </Sheet>
  )
}
