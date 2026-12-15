import { toast } from "sonner"

import { controllerState } from "@/features/chat/controller-state"
import { groupChatMessages } from "@/features/chat/group-messages"
import { mergeHistoryMessages } from "@/features/chat/history"
import {
  readStoredSessionId,
  writeStoredSessionId,
} from "@/features/chat/state"
import i18n from "@/i18n"
import {
  type ChatAttachment,
  getChatState,
  updateChatStore,
} from "@/store/chat"

interface SendChatMessageInput {
  content: string
  attachments?: ChatAttachment[]
  thinkingLevel?: string
  action?: "send" | "regenerate" | "edit"
  targetMessageId?: string
  taskAction?: "stop" | "resume_answer"
}

export function sendChatMessage({
  content,
  attachments = [],
  thinkingLevel,
  action = "send",
  targetMessageId,
  taskAction,
}: SendChatMessageInput) {
  if (
    !controllerState.wsRef ||
    controllerState.wsRef.readyState !== WebSocket.OPEN
  ) {
    console.warn("WebSocket not connected")
    return false
  }

  const normalizedContent = content.trim()
  if (taskAction) {
    const id = `task-${++controllerState.msgIdCounter}-${Date.now()}`
    try {
      controllerState.wsRef.send(
        JSON.stringify({
          type: "message.send",
          id,
          payload: { task_action: taskAction },
        }),
      )
      controllerState.pendingStatusWatchUntil = Date.now() + 10_000
      return true
    } catch (error) {
      console.error("Failed to send Pico task action:", error)
      return false
    }
  }
  const normalizedAttachments = attachments
    .filter(
      (attachment) =>
        attachment.url &&
        (attachment.status === undefined || attachment.status === "ready"),
    )
    .map((attachment) => ({ ...attachment }))

  if (
    action === "send" &&
    !normalizedContent &&
    normalizedAttachments.length === 0
  ) {
    return false
  }

  const socket = controllerState.wsRef
  const id = `msg-${++controllerState.msgIdCounter}-${Date.now()}`
  const previousState = getChatState()
  const previousTargetIndex = targetMessageId
    ? previousState.messages.findIndex(
        (message) => message.id === targetMessageId,
      )
    : -1
  if (action !== "send" && previousTargetIndex < 0) {
    return false
  }
  controllerState.historyRefreshGeneration += 1
  const payload: Record<string, unknown> = {
    content: normalizedContent,
    media: normalizedAttachments
      .filter((attachment) => attachment.url.startsWith("data:image/"))
      .map((attachment) => attachment.url),
    attachments: normalizedAttachments.map((attachment) => ({
      ...(attachment.id ? { id: attachment.id } : {}),
      type: attachment.type,
      url: attachment.url,
      ...(attachment.filename ? { filename: attachment.filename } : {}),
      ...(attachment.contentType
        ? { content_type: attachment.contentType }
        : {}),
    })),
  }
  if (thinkingLevel) payload.thinking_level = thinkingLevel
  const activeProjectId = previousState.activeProjectId
  if (activeProjectId) payload.project_id = activeProjectId
  if (action === "regenerate" && targetMessageId)
    payload.regenerate_from_message_id = targetMessageId
  if (action === "edit" && targetMessageId)
    payload.edit_message_id = targetMessageId

  const deliveryRequest = {
    id,
    encoded: JSON.stringify({ type: "message.send", id, payload }),
  }
  const restoreOptimisticState = () =>
    updateChatStore((prev) => ({
      ...prev,
      messages: mergeHistoryMessages(
        previousState.messages,
        prev.messages.filter((message) => message.deliveryRequest?.id !== id),
      ),
      isTyping: previousState.isTyping,
      interrupted: previousState.interrupted,
      activeTurn: previousState.activeTurn,
    }))

  updateChatStore((prev) => {
    const targetIndex = targetMessageId
      ? prev.messages.findIndex((message) => message.id === targetMessageId)
      : -1
    if (action === "regenerate") {
      const reply = groupChatMessages(
        prev.messages.slice(0, targetIndex + 1),
      ).at(-1)
      const firstPart = reply?.kind === "reply" ? reply.parts[0] : undefined
      const firstMessageId =
        firstPart && firstPart.kind !== "process"
          ? firstPart.message.id
          : firstPart?.messages[0]?.id
      const start = firstMessageId
        ? prev.messages.findIndex((message) => message.id === firstMessageId)
        : targetIndex
      return {
        messages: start >= 0 ? prev.messages.slice(0, start) : prev.messages,
        isTyping: true,
        interrupted: false,
        activeTurn: undefined,
      }
    }
    if (action === "edit") {
      return {
        messages:
          targetIndex >= 0
            ? [
                ...prev.messages.slice(0, targetIndex),
                {
                  ...prev.messages[targetIndex],
                  content: normalizedContent,
                  attachments:
                    normalizedAttachments.length > 0
                      ? normalizedAttachments
                      : undefined,
                  deliveryStatus: "sending" as const,
                  deliveryRequest,
                },
              ]
            : prev.messages,
        isTyping: true,
        interrupted: false,
        activeTurn: undefined,
      }
    }
    return {
      messages: [
        ...prev.messages,
        {
          id,
          role: "user",
          turnId: prev.activeTurn?.turnId,
          content: normalizedContent,
          attachments:
            normalizedAttachments.length > 0
              ? normalizedAttachments
              : undefined,
          timestamp: Date.now(),
          deliveryStatus: "sending",
          deliveryRequest,
        },
      ],
      isTyping: true,
      interrupted: false,
    }
  })

  try {
    socket.send(deliveryRequest.encoded)
  } catch (error) {
    console.error("Failed to send pico message:", error)
    controllerState.pendingOptimisticActions.delete(id)
    if (action === "regenerate" || action === "edit") {
      restoreOptimisticState()
    } else {
      updateChatStore((prev) => ({
        messages: prev.messages.filter((message) => message.id !== id),
        isTyping: false,
      }))
    }
    return false
  }

  controllerState.pendingStatusWatchUntil = Date.now() + 10_000
  if (action === "regenerate" || action === "edit") {
    controllerState.pendingOptimisticActions.set(id, restoreOptimisticState)
  }
  try {
    if (readStoredSessionId() !== previousState.activeSessionId) {
      writeStoredSessionId(previousState.activeSessionId)
    }
  } catch (error) {
    console.warn("Failed to remember the active chat session:", error)
  }
  return true
}

export function retryChatMessage(id: string) {
  const message = getChatState().messages.find((item) => item.id === id)
  const request = message?.deliveryRequest
  if (
    !request ||
    (message.deliveryStatus !== "unknown" &&
      message.deliveryStatus !== "failed") ||
    !controllerState.wsRef ||
    controllerState.wsRef.readyState !== WebSocket.OPEN
  )
    return false
  controllerState.historyRefreshGeneration += 1
  try {
    controllerState.wsRef.send(request.encoded)
    controllerState.pendingStatusWatchUntil = Date.now() + 10_000
    updateChatStore((prev) => ({
      messages: prev.messages.map((item) =>
        item.id === id ? { ...item, deliveryStatus: "sending" } : item,
      ),
    }))
    return true
  } catch (error) {
    console.error("Failed to retry pico message:", error)
    toast.error(i18n.t("chat.deliveryRetryFailed"))
    return false
  }
}

export function respondToApproval({
  approve,
  scope = "once",
}: {
  approve: boolean
  scope?: "once" | "session"
}) {
  const pendingApproval = getChatState().pendingApproval
  if (
    !pendingApproval ||
    pendingApproval.isResponding ||
    !controllerState.wsRef ||
    controllerState.wsRef.readyState !== WebSocket.OPEN
  ) {
    return false
  }

  updateChatStore({
    pendingApproval: { ...pendingApproval, isResponding: true },
  })
  try {
    controllerState.wsRef.send(
      JSON.stringify({
        type: "approval.respond",
        id: pendingApproval.id,
        payload: {
          approval_id: pendingApproval.id,
          approve,
          scope: approve ? scope : "once",
        },
      }),
    )
    return true
  } catch (error) {
    console.error("Failed to respond to approval:", error)
    updateChatStore({
      pendingApproval: { ...pendingApproval, isResponding: false },
    })
    toast.error(i18n.t("chat.approvalSendFailed"))
    return false
  }
}
