import { launcherFetch } from "@/api/http"

export interface InboxItem {
  id: string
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

export interface Bot {
  id: string
  name: string
  role: "main" | "internal"
  description?: string
  channels?: string[]
  status: "connected" | "working" | "waiting" | "idle"
  working: number
  waiting: number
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

export async function getBots(): Promise<{ items: Bot[]; main_bot: string }> {
  const response = await launcherFetch("/api/bots")
  if (!response.ok) throw new Error("Failed to load bots")
  return response.json()
}
