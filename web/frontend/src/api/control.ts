import { launcherFetch } from "@/api/http"

export type ControlTaskState =
  | "queued"
  | "running"
  | "awaiting_controller"
  | "waiting_user"
  | "paused"
  | "completed"
  | "failed"
  | "stopped"

export interface ControlSession {
  id: string
  key: string
  title: string
  controller: boolean
}

export interface ControlTask {
  id: string
  controller: string
  target: string
  bot?: string
  executor?: string
  instruction: string
  state: ControlTaskState
  result?: string
  error?: string
  revoked?: boolean
  version: number
  created_at: string
  updated_at: string
}

async function json<T>(response: Response): Promise<T> {
  if (!response.ok) throw new Error(await response.text())
  return response.json() as Promise<T>
}

export async function listControlSessions() {
  return json<ControlSession[]>(await launcherFetch("/api/control/sessions"))
}

export async function listControlTasks(params: {
  controller?: string
  target?: string
  need_user?: boolean
}) {
  const query = new URLSearchParams()
  for (const [key, value] of Object.entries(params)) {
    if (value) query.set(key, String(value))
  }
  return json<ControlTask[]>(
    await launcherFetch(`/api/control/tasks?${query.toString()}`),
  )
}

export async function setControlController(sessionKey: string) {
  return json<{ session_key: string }>(
    await launcherFetch("/api/control/controllers", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ session_key: sessionKey }),
    }),
  )
}

export async function attachControlTarget(
  controllerKey: string,
  targetKey: string,
) {
  return json(
    await launcherFetch("/api/control/links", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        controller_key: controllerKey,
        target_key: targetKey,
      }),
    }),
  )
}

export async function actionControlTask(
  task: ControlTask,
  action: "pause" | "resume" | "retry" | "cancel",
) {
  return json<ControlTask>(
    await launcherFetch(`/api/control/tasks/${task.id}/actions`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ action, version: task.version }),
    }),
  )
}

export async function takeoverControlTask(task: ControlTask) {
  return json<ControlTask>(
    await launcherFetch(`/api/control/tasks/${task.id}/takeover`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ version: task.version }),
    }),
  )
}
