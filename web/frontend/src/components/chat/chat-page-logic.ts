import type { ChatInputDisabledReason } from "@/components/chat/chat-composer"
import { groupChatMessages } from "@/features/chat/group-messages"
import type { ChatReplyRow } from "@/features/chat/group-messages"
import type {
  ChatActivity,
  ChatMessage,
  ChatPlanStep,
  ChatStoreState,
  ChatTurnHistory,
  ConnectionState,
} from "@/store/chat"
import type { GatewayState } from "@/store/gateway"

export function resolveChatInputDisabledReason({
  hasDefaultModel,
  connectionState,
  gatewayState,
}: {
  hasDefaultModel: boolean
  connectionState: ConnectionState
  gatewayState: GatewayState
}): ChatInputDisabledReason | null {
  if (!hasDefaultModel) {
    return "noDefaultModel"
  }
  if (gatewayState === "unknown") {
    return "gatewayUnknown"
  }
  if (gatewayState === "starting") {
    return "gatewayStarting"
  }
  if (gatewayState === "restarting") {
    return "gatewayRestarting"
  }
  if (gatewayState === "stopping") {
    return "gatewayStopping"
  }
  if (gatewayState === "stopped") {
    return "gatewayStopped"
  }
  if (gatewayState === "error") {
    return "gatewayError"
  }
  if (connectionState === "connecting") {
    return "websocketConnecting"
  }
  if (connectionState === "error") {
    return "websocketError"
  }
  if (connectionState === "disconnected") {
    return "websocketDisconnected"
  }
  return null
}

export type ChatStreamRow =
  | { kind: "loadOlder" }
  | { kind: "historyLoading" }
  | { kind: "historyError" }
  | { kind: "empty" }
  | { kind: "message"; message: ChatMessage }
  | ChatReplyRow
  | { kind: "working" }
  | {
      kind: "activity"
      plan?: ChatPlanStep[]
      activities?: ChatActivity[]
      history?: ChatTurnHistory[]
    }

export function buildChatStreamRows({
  messages,
  turnHistory,
  activeTurn,
  recentActivities,
  recentPlan,
  isTyping,
  hasOlderHistory,
  isHistoryLoading,
  historyError,
}: {
  messages: ChatMessage[]
  turnHistory?: ChatTurnHistory[]
  activeTurn?: ChatStoreState["activeTurn"]
  recentActivities?: ChatActivity[]
  recentPlan?: ChatPlanStep[]
  isTyping: boolean
  hasOlderHistory?: boolean
  isHistoryLoading: boolean
  historyError?: boolean
}): ChatStreamRow[] {
  const rows: ChatStreamRow[] = []
  if (hasOlderHistory && !isHistoryLoading) rows.push({ kind: "loadOlder" })
  if (isHistoryLoading) rows.push({ kind: "historyLoading" })
  if (!isHistoryLoading && historyError) rows.push({ kind: "historyError" })
  if (
    !isHistoryLoading &&
    !historyError &&
    messages.length === 0 &&
    !isTyping
  ) {
    rows.push({ kind: "empty" })
  }
  const executionByTurn = new Map(
    (turnHistory ?? []).map((turn) => [turn.turnId, turn]),
  )
  const groupedRows: ChatStreamRow[] = groupChatMessages(messages).map(
    (row) => {
      if (row.kind !== "reply") return row
      const execution = executionByTurn.get(row.id)
      if (!execution) return row
      executionByTurn.delete(row.id)
      return { ...row, execution }
    },
  )
  const lastGroupedIndex = activeTurn?.turnId
    ? groupedRows.findIndex(
        (row) => row.kind === "reply" && row.id === activeTurn.turnId,
      )
    : groupedRows.length - 1
  const lastGroupedRow = groupedRows[lastGroupedIndex]
  const replyIsActive =
    Boolean(activeTurn || isTyping) && lastGroupedRow?.kind === "reply"
  if (replyIsActive) {
    groupedRows[lastGroupedIndex] = { ...lastGroupedRow, active: true }
  }
  rows.push(...groupedRows)
  if ((isTyping || activeTurn) && !replyIsActive) {
    rows.push({ kind: "working" })
  }
  if (!isHistoryLoading && !historyError && !activeTurn) {
    rows.push({
      kind: "activity",
      plan: turnHistory?.length ? undefined : recentPlan,
      activities: turnHistory?.length ? undefined : recentActivities,
      history: [...executionByTurn.values()],
    })
  }
  return rows
}

export function chatStreamRowKey(row: ChatStreamRow): string {
  return row.kind === "message"
    ? `message:${row.message.id}`
    : row.kind === "reply"
      ? `reply:${row.id}`
      : row.kind
}

export function estimateChatStreamRow(row: ChatStreamRow): number {
  switch (row.kind) {
    case "loadOlder":
      return 56
    case "historyLoading":
    case "historyError":
      return 104
    case "empty":
      return 420
    case "working":
      return 56
    case "activity":
      return 180
    case "reply": {
      const contentHeight = row.parts.reduce((height, part) => {
        return (
          height +
          (part.kind === "process"
            ? 40
            : 32 + Math.floor(part.message.content.length / 3))
        )
      }, 0)
      return Math.max(56, Math.min(1200, 24 + contentHeight))
    }
    case "message": {
      const chars = row.message.content?.length || 0
      if (row.message.role === "user") {
        return Math.max(56, Math.min(300, 48 + Math.floor(chars / 5)))
      }
      return Math.max(80, Math.min(1200, 64 + Math.floor(chars / 3)))
    }
    default:
      return 112
  }
}
