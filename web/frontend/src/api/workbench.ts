import { launcherFetch } from "@/api/http"

export interface InboxItem {
  id: string
  bot_id?: string
  kind:
    "conversation" | "approval" | "work" | "interruption" | "channel_failure"
  title: string
  detail?: string
  error?: string
  session_key: string
  session_id?: string
  resource_id?: string
  version: string
  updated_at: string
  read: boolean
  message_count?: number
  actions?: string[]
}

export type BotStatus =
  "waiting" | "failed" | "running" | "unavailable" | "idle"

export type BotModelConfig =
  | string
  | {
      primary: string
      fallbacks?: string[]
    }

export interface Bot {
  id: string
  name: string
  role: "main" | "internal"
  avatar?: string
  description?: string
  channels?: string[]
  archived?: boolean
  status: BotStatus
  working: number
  waiting: number
  failed: number
  effective_model?: string
  model_inherited?: boolean
  model_available: boolean
}

export interface BotDetail extends Bot {
  instructions?: string
  model?: BotModelConfig
  tools: string[] | null
  skills: string[] | null
}

export interface CreateBotInput {
  id: string
  name: string
  avatar?: string
  description?: string
  instructions?: string
  model?: BotModelConfig | null
  tools?: string[] | null
  skills?: string[] | null
}

export interface UpdateBotInput {
  name?: string
  avatar?: string
  description?: string
  instructions?: string
  model?: BotModelConfig | null
  tools?: string[] | null
  skills?: string[] | null
}

export async function getInbox(): Promise<InboxItem[]> {
  const response = await launcherFetch("/api/inbox")
  if (!response.ok) throw new Error("Failed to load inbox")
  return ((await response.json()) as { items: InboxItem[] }).items
}

export async function markInboxRead(
  items: Pick<InboxItem, "id" | "version">[],
): Promise<void> {
  const response = await launcherFetch("/api/inbox/read", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ items }),
  })
  if (!response.ok) throw new Error("Failed to mark inbox read")
}

export async function actOnInboxItem(
  item: Pick<InboxItem, "id" | "version">,
  action: string,
): Promise<void> {
  const response = await launcherFetch("/api/inbox/actions", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      id: item.id,
      version: item.version,
      action,
    }),
  })
  if (!response.ok) {
    throw new Error((await response.text()) || "Failed to act on inbox item")
  }
}

async function readBotError(response: Response): Promise<string> {
  const text = await response.text().catch(() => "")
  if (!text) return `API error: ${response.status}`
  try {
    const body = JSON.parse(text) as { error?: string; errors?: string[] }
    if (Array.isArray(body.errors) && body.errors.length > 0) {
      return body.errors.join("; ")
    }
    if (body.error) return body.error
  } catch {
    // Plain-text errors are returned by http.Error.
  }
  return text
}

async function botRequest<T>(path: string, options?: RequestInit): Promise<T> {
  const response = await launcherFetch(path, options)
  if (!response.ok) {
    throw new Error(await readBotError(response))
  }
  return response.json() as Promise<T>
}

export async function getBots(options?: {
  archived?: boolean
}): Promise<{ items: Bot[]; main_bot: string }> {
  const query = options?.archived ? "?archived=1" : ""
  const response = await launcherFetch(`/api/bots${query}`)
  if (!response.ok) throw new Error("Failed to load bots")
  return response.json()
}

export async function getBot(id: string): Promise<BotDetail> {
  return botRequest<BotDetail>(`/api/bots/${encodeURIComponent(id)}`)
}

export async function createBot(input: CreateBotInput): Promise<BotDetail> {
  return botRequest<BotDetail>("/api/bots", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(input),
  })
}

export async function updateBot(
  id: string,
  update: UpdateBotInput,
): Promise<BotDetail> {
  return botRequest<BotDetail>(`/api/bots/${encodeURIComponent(id)}`, {
    method: "PATCH",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(update),
  })
}

export async function archiveBot(id: string): Promise<BotDetail> {
  return botRequest<BotDetail>(`/api/bots/${encodeURIComponent(id)}/archive`, {
    method: "POST",
  })
}

export async function restoreBot(id: string): Promise<BotDetail> {
  return botRequest<BotDetail>(`/api/bots/${encodeURIComponent(id)}/restore`, {
    method: "POST",
  })
}

export function botModelPrimary(model?: BotModelConfig): string {
  if (!model) return ""
  return typeof model === "string" ? model : model.primary
}
