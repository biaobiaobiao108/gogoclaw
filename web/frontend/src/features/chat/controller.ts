import { getDefaultStore } from "jotai"
import { toast } from "sonner"

import {
  connectionGeneration,
  invalidateConnectionGeneration,
  nextConnectionGeneration,
  reconnectAttemptCount,
  resetReconnectAttempts,
  scheduleReconnect as scheduleChatReconnect,
  setMaintainConnection,
} from "@/features/chat/chat-connection"
export { saveMessageFeedback } from "@/features/chat/controller-feedback"
import { groupChatMessages } from "@/features/chat/group-messages"
import {
  hasUnconfirmedEdit,
  historyMetadataPatch,
  loadOlderSessionHistory,
  loadSessionHistory,
  mergeHistoryMessages,
  refreshPaginatedMessages,
} from "@/features/chat/history"
import { handlePicoMessage, type PicoMessage } from "@/features/chat/protocol"
import {
  clearStoredSessionId,
  generateSessionId,
  readStoredSessionId,
  writeStoredSessionId,
} from "@/features/chat/state"
import { invalidateSocket, isCurrentSocket } from "@/features/chat/websocket"
import i18n from "@/i18n"
import {
  type ChatAttachment,
  type ChatStoreState,
  getChatState,
  updateChatStore,
} from "@/store/chat"
import { gatewayAtom, type GatewayState } from "@/store/gateway"

const store = getDefaultStore()

let wsRef: WebSocket | null = null
let isConnecting = false
let msgIdCounter = 0
let activeSessionIdRef = getChatState().activeSessionId
let initialized = false
let unsubscribeGateway: (() => void) | null = null
let hydratePromise: Promise<void> | null = null
let connectionSuspended = false
let turnStatusTimer: number | null = null
let sessionSelectionGeneration = 0
let sessionSelectionRequest: AbortController | undefined
let historyGeneration = 0
let historyRefreshGeneration = 0
let pendingStatusWatchUntil = 0
let branchRequestCounter = 0
let branchSwitchTimer: number | null = null
const pendingOptimisticActions = new Map<string, () => void>()

function scheduleReconnect(generation: number, sessionId: string) {
  scheduleChatReconnect(
    generation,
    sessionId,
    (candidate) => candidate === activeSessionIdRef,
    () => store.get(gatewayAtom).status === "running",
    () => void connectChat(),
  )
}

function needsActiveSessionHydration(): boolean {
  const state = getChatState()
  const storedSessionId = readStoredSessionId()

  return Boolean(
    storedSessionId &&
    storedSessionId === state.activeSessionId &&
    !state.hasHydratedActiveSession,
  )
}

function setActiveSession(sessionId: string, patch: Partial<ChatStoreState>) {
  pendingOptimisticActions.clear()
  activeSessionIdRef = sessionId
  updateChatStore({ ...patch, activeSessionId: sessionId })
}

function clearBranchSwitchTimer() {
  if (branchSwitchTimer !== null) {
    window.clearTimeout(branchSwitchTimer)
    branchSwitchTimer = null
  }
}

function disconnectChatInternal({
  clearDesiredConnection,
}: {
  clearDesiredConnection: boolean
}) {
  invalidateConnectionGeneration()
  if (turnStatusTimer !== null) {
    window.clearInterval(turnStatusTimer)
    turnStatusTimer = null
  }
  clearBranchSwitchTimer()
  pendingStatusWatchUntil = 0

  if (clearDesiredConnection) {
    setMaintainConnection(false)
  }

  const socket = wsRef
  wsRef = null
  isConnecting = false

  invalidateSocket(socket)

  updateChatStore({
    connectionState: "disconnected",
    isTyping: false,
    activeTurn: undefined,
    pendingApproval: undefined,
    interrupted: false,
    isBranchSwitching: false,
    branchSwitchRequestId: undefined,
  })
  updateChatStore((prev) => ({
    messages: prev.messages.map((message) =>
      message.deliveryStatus === "sending"
        ? { ...message, deliveryStatus: "unknown" }
        : message,
    ),
  }))
}

export async function connectChat() {
  if (connectionSuspended) {
    return
  }
  if (
    getChatState().conversationKind &&
    getChatState().conversationKind !== "web"
  ) {
    return
  }
  if (
    store.get(gatewayAtom).status !== "running" ||
    needsActiveSessionHydration()
  ) {
    return
  }

  if (
    isConnecting ||
    (wsRef &&
      (wsRef.readyState === WebSocket.OPEN ||
        wsRef.readyState === WebSocket.CONNECTING))
  ) {
    return
  }

  const generation = nextConnectionGeneration()
  isConnecting = true
  updateChatStore({ connectionState: "connecting" })

  try {
    const sessionId = activeSessionIdRef

    if (generation !== connectionGeneration()) {
      isConnecting = false
      return
    }

    const wsScheme = window.location.protocol === "https:" ? "wss:" : "ws:"
    const wsUrl = `${wsScheme}//${window.location.host}/pico/ws`
    const agentId = getChatState().activeAgentId
    const url = `${wsUrl}?session_id=${encodeURIComponent(sessionId)}${agentId ? `&agent_id=${encodeURIComponent(agentId)}` : ""}`
    const socket = new WebSocket(url)
    let checkedInitialCompletion = false

    if (generation !== connectionGeneration()) {
      isConnecting = false
      invalidateSocket(socket)
      return
    }

    socket.onopen = () => {
      if (
        !isCurrentSocket({
          socket,
          currentSocket: wsRef,
          generation,
          currentGeneration: connectionGeneration(),
          sessionId,
          currentSessionId: activeSessionIdRef,
        })
      ) {
        return
      }
      updateChatStore({ connectionState: "connected" })
      isConnecting = false
      let firstStatusRequest = true
      const requestTurnStatus = () => {
        const state = getChatState()
        const activeWork =
          Boolean(state.activeTurn) ||
          state.isTyping ||
          Date.now() < pendingStatusWatchUntil
        if (!firstStatusRequest && !activeWork) return
        if (socket.readyState === WebSocket.OPEN) {
          socket.send(
            JSON.stringify({
              type: "turn.status.get",
              payload: {
                include_recovery: firstStatusRequest || activeWork,
              },
            }),
          )
          firstStatusRequest = false
        }
      }
      requestTurnStatus()
      turnStatusTimer = window.setInterval(requestTurnStatus, 2000)
      const reconnected = reconnectAttemptCount() > 0
      resetReconnectAttempts()
      // Reconcile messages produced while the socket was disconnected.
      if (reconnected)
        void loadSessionHistory(sessionId)
          .then((history) => {
            if (
              !isCurrentSocket({
                socket,
                currentSocket: wsRef,
                generation,
                currentGeneration: connectionGeneration(),
                sessionId,
                currentSessionId: activeSessionIdRef,
              })
            ) {
              return
            }
            updateChatStore((prev) => ({
              messages: mergeHistoryMessages(history.messages, prev.messages),
              ...historyMetadataPatch(history),
              historyCursor: prev.hasLoadedOlderHistory
                ? prev.historyCursor
                : history.nextCursor,
              hasOlderHistory: prev.hasLoadedOlderHistory
                ? prev.hasOlderHistory
                : history.hasOlder,
            }))
          })
          .catch((error) => {
            console.warn(
              "Failed to reconcile chat history after reconnect:",
              error,
            )
          })
    }

    socket.onmessage = (event) => {
      if (
        !isCurrentSocket({
          socket,
          currentSocket: wsRef,
          generation,
          currentGeneration: connectionGeneration(),
          sessionId,
          currentSessionId: activeSessionIdRef,
        })
      ) {
        return
      }

      try {
        const message = JSON.parse(event.data) as PicoMessage
        const previousState = getChatState()
        const wasActive =
          Boolean(previousState.activeTurn) || previousState.isTyping
        const hadPendingOptimisticAction = pendingOptimisticActions.size > 0
        const deliveryId = handlePicoMessage(message, sessionId, {
          onBranchUpdated: () => {
            clearBranchSwitchTimer()
            void refreshActiveSessionHistory(sessionId, true)
          },
          onRequestError: (requestId) => {
            if (requestId.startsWith("branch-")) clearBranchSwitchTimer()
            const restore = pendingOptimisticActions.get(requestId)
            if (!restore) return
            restore()
            pendingOptimisticActions.delete(requestId)
          },
          onTurnSettled: (completion) => {
            const loaded = previousState.historyTurn
            const completionChanged =
              completion &&
              (loaded?.turnId !== completion.turnId ||
                loaded.status !== completion.status)
            if (
              !previousState.activeTurn &&
              previousState.messages.some(
                (entry) =>
                  hasUnconfirmedEdit(entry) &&
                  (!completionChanged || entry.deliveryStatus !== "accepted"),
              )
            )
              return
            const settledWork =
              wasActive ||
              hadPendingOptimisticAction ||
              (Date.now() < pendingStatusWatchUntil && completionChanged)
            if (settledWork) pendingStatusWatchUntil = 0
            pendingOptimisticActions.clear()
            let historyChanged = false
            if (
              !checkedInitialCompletion &&
              completion &&
              ["completed", "failed", "interrupted"].includes(completion.status)
            ) {
              checkedInitialCompletion = true
              // The current turn can finish after the initial HTTP history
              // response but before the new socket sees any live frames.
              historyChanged = Boolean(completionChanged)
            }
            if (settledWork || historyChanged)
              void refreshActiveSessionHistory(
                sessionId,
                hadPendingOptimisticAction,
              )
            if (settledWork)
              window.dispatchEvent(new Event("chat-session-list-updated"))
          },
        })
        if (
          message.type === "message.ack" &&
          message.payload?.status === "duplicate" &&
          previousState.messages.some(
            (entry) =>
              hasUnconfirmedEdit(entry) &&
              entry.deliveryRequest?.id === message.payload?.request_id,
          )
        ) {
          pendingOptimisticActions.delete(String(message.payload.request_id))
          void refreshActiveSessionHistory(sessionId, true)
        }
        if (deliveryId && socket.readyState === WebSocket.OPEN) {
          socket.send(
            JSON.stringify({
              type: "delivery.ack",
              payload: { delivery_id: deliveryId },
            }),
          )
        }
      } catch {
        console.warn("Invalid message from pico")
      }
    }

    socket.onclose = () => {
      if (
        !isCurrentSocket({
          socket,
          currentSocket: wsRef,
          generation,
          currentGeneration: connectionGeneration(),
          sessionId,
          currentSessionId: activeSessionIdRef,
        })
      ) {
        return
      }
      wsRef = null
      isConnecting = false
      if (turnStatusTimer !== null) {
        window.clearInterval(turnStatusTimer)
        turnStatusTimer = null
      }
      updateChatStore({
        connectionState: "disconnected",
      })
      updateChatStore((prev) => ({
        messages: prev.messages.map((message) =>
          message.deliveryStatus === "sending"
            ? { ...message, deliveryStatus: "unknown" }
            : message,
        ),
      }))
      scheduleReconnect(generation, sessionId)
    }

    socket.onerror = () => {
      if (
        !isCurrentSocket({
          socket,
          currentSocket: wsRef,
          generation,
          currentGeneration: connectionGeneration(),
          sessionId,
          currentSessionId: activeSessionIdRef,
        })
      ) {
        return
      }
      isConnecting = false
      updateChatStore({ connectionState: "error" })
      scheduleReconnect(generation, sessionId)
    }

    wsRef = socket
  } catch (error) {
    if (generation !== connectionGeneration()) {
      isConnecting = false
      return
    }
    console.error("Failed to connect to pico:", error)
    updateChatStore({ connectionState: "error" })
    isConnecting = false
    scheduleReconnect(generation, activeSessionIdRef)
  }
}

export function disconnectChat() {
  disconnectChatInternal({ clearDesiredConnection: true })
}

export async function resumeChatSession() {
  const state = getChatState()
  if (state.conversationKind && state.conversationKind !== "web") {
    return
  }
  if (store.get(gatewayAtom).status !== "running") {
    return
  }
  setMaintainConnection(true)
  await connectChat()
}

// Suspends the live socket for read-only views such as archived bots until
// the view clears the suspension.
export function setChatConnectionSuspended(suspended: boolean) {
  if (connectionSuspended === suspended) return
  connectionSuspended = suspended
  if (suspended) {
    disconnectChat()
    return
  }
  const state = getChatState()
  if (
    (!state.conversationKind || state.conversationKind === "web") &&
    store.get(gatewayAtom).status === "running" &&
    !needsActiveSessionHydration()
  ) {
    setMaintainConnection(true)
    void connectChat()
  }
}

export async function hydrateActiveSession({
  force = false,
}: { force?: boolean } = {}) {
  if (hydratePromise) {
    return hydratePromise
  }

  const state = getChatState()
  const storedSessionId = readStoredSessionId()

  if (
    !storedSessionId ||
    (!force && state.hasHydratedActiveSession) ||
    storedSessionId !== state.activeSessionId
  ) {
    if (!state.hasHydratedActiveSession) {
      updateChatStore({ hasHydratedActiveSession: true })
    }
    return
  }

  updateChatStore({ isHistoryLoading: true, historyError: false })
  hydratePromise = loadSessionHistory(storedSessionId)
    .then((history) => {
      const currentState = getChatState()
      if (currentState.activeSessionId !== storedSessionId) {
        return
      }

      const activeSessionTitle =
        currentState.activeSessionTitle ?? history.title
      if (currentState.messages.length > 0) {
        updateChatStore({
          activeSessionTitle,
          messages: mergeHistoryMessages(
            history.messages,
            currentState.messages,
          ),
          ...historyMetadataPatch(history),
          hasHydratedActiveSession: true,
          isHistoryLoading: false,
          historyError: false,
          historyCursor: history.nextCursor,
          hasOlderHistory: history.hasOlder,
        })
        return
      }

      updateChatStore({
        activeSessionTitle,
        messages: history.messages,
        ...historyMetadataPatch(history),
        isTyping: false,
        hasHydratedActiveSession: true,
        isHistoryLoading: false,
        historyError: false,
        historyCursor: history.nextCursor,
        hasOlderHistory: history.hasOlder,
      })
    })
    .catch((error) => {
      console.error("Failed to restore last session history:", error)

      const currentState = getChatState()
      if (currentState.activeSessionId !== storedSessionId) {
        return
      }

      if (currentState.messages.length > 0) {
        updateChatStore({
          hasHydratedActiveSession: true,
          isHistoryLoading: false,
          historyError: true,
        })
        return
      }

      toast.error(i18n.t("chat.historyOpenFailed"))
      updateChatStore({
        messages: [],
        isTyping: false,
        hasHydratedActiveSession: true,
        isHistoryLoading: false,
        historyError: true,
      })
    })
    .finally(() => {
      hydratePromise = null
    })

  return hydratePromise
}

export function retryActiveSessionHistory() {
  return hydrateActiveSession({ force: true })
}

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
  if (!wsRef || wsRef.readyState !== WebSocket.OPEN) {
    console.warn("WebSocket not connected")
    return false
  }

  const normalizedContent = content.trim()
  if (taskAction) {
    const id = `task-${++msgIdCounter}-${Date.now()}`
    try {
      wsRef.send(
        JSON.stringify({
          type: "message.send",
          id,
          payload: { task_action: taskAction },
        }),
      )
      pendingStatusWatchUntil = Date.now() + 10_000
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

  const socket = wsRef
  const id = `msg-${++msgIdCounter}-${Date.now()}`
  const previousState = getChatState()
  const previousTargetIndex = targetMessageId
    ? previousState.messages.findIndex(
        (message) => message.id === targetMessageId,
      )
    : -1
  if (action !== "send" && previousTargetIndex < 0) {
    return false
  }
  historyRefreshGeneration += 1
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
    pendingOptimisticActions.delete(id)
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

  pendingStatusWatchUntil = Date.now() + 10_000
  if (action === "regenerate" || action === "edit") {
    pendingOptimisticActions.set(id, restoreOptimisticState)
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
    !wsRef ||
    wsRef.readyState !== WebSocket.OPEN
  )
    return false
  historyRefreshGeneration += 1
  try {
    wsRef.send(request.encoded)
    pendingStatusWatchUntil = Date.now() + 10_000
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

export async function refreshActiveSessionHistory(
  sessionId?: string,
  replaceHistory = false,
) {
  const expectedSessionId = sessionId ?? activeSessionIdRef
  const selection = sessionSelectionGeneration
  const refresh = ++historyRefreshGeneration
  if (replaceHistory) {
    historyGeneration += 1
    updateChatStore({ isLoadingOlderHistory: false })
  }
  const initialState = getChatState()
  try {
    const history = await loadSessionHistory(expectedSessionId)
    const current = getChatState()
    if (
      current.activeSessionId !== expectedSessionId ||
      selection !== sessionSelectionGeneration ||
      refresh !== historyRefreshGeneration ||
      current.messages !== initialState.messages ||
      current.activeTurn ||
      (current.isTyping && !initialState.isTyping) ||
      (current.pendingApproval &&
        current.pendingApproval !== initialState.pendingApproval)
    ) {
      return
    }
    const preservePagination = !replaceHistory && current.hasLoadedOlderHistory
    updateChatStore({
      messages: preservePagination
        ? refreshPaginatedMessages(history.messages, current.messages)
        : history.messages,
      ...historyMetadataPatch(history),
      historyCursor: preservePagination
        ? current.historyCursor
        : history.nextCursor,
      hasOlderHistory: preservePagination
        ? current.hasOlderHistory
        : history.hasOlder,
      ...(replaceHistory
        ? { hasLoadedOlderHistory: false, isLoadingOlderHistory: false }
        : {}),
      isTyping: false,
      activeTurn: undefined,
      pendingApproval: undefined,
      historyError: false,
    })
  } catch (error) {
    console.error("Failed to refresh chat history:", error)
  }
}

export function selectChatBranch(branchId: string) {
  if (!wsRef || wsRef.readyState !== WebSocket.OPEN) {
    toast.error(i18n.t("chat.branchSwitchFailed"))
    return false
  }
  const state = getChatState()
  if (state.isBranchSwitching) return false
  if (state.activeTurn || state.isTyping) {
    toast.error(i18n.t("chat.branchBusy"))
    return false
  }
  const requestId = `branch-${++branchRequestCounter}-${Date.now()}`
  clearBranchSwitchTimer()
  updateChatStore({
    isBranchSwitching: true,
    branchSwitchRequestId: requestId,
  })
  try {
    wsRef.send(
      JSON.stringify({
        type: "branch.select",
        id: requestId,
        payload: { branch_id: branchId },
      }),
    )
    branchSwitchTimer = window.setTimeout(() => {
      branchSwitchTimer = null
      if (getChatState().branchSwitchRequestId !== requestId) return
      updateChatStore({
        isBranchSwitching: false,
        branchSwitchRequestId: undefined,
      })
      toast.error(i18n.t("chat.branchSwitchFailed"))
    }, 30_000)
    return true
  } catch (error) {
    console.error("Failed to select chat branch:", error)
    clearBranchSwitchTimer()
    updateChatStore({
      isBranchSwitching: false,
      branchSwitchRequestId: undefined,
    })
    toast.error(i18n.t("chat.branchSwitchFailed"))
    return false
  }
}

export async function loadOlderChatHistory(): Promise<boolean> {
  const state = getChatState()
  if (
    !state.historyCursor ||
    !state.hasOlderHistory ||
    state.isLoadingOlderHistory
  ) {
    return false
  }
  const sessionId = state.activeSessionId
  const selection = historyGeneration
  const cursor = state.historyCursor
  updateChatStore({ isLoadingOlderHistory: true })
  try {
    const history = await loadOlderSessionHistory(sessionId, cursor)
    if (
      getChatState().activeSessionId !== sessionId ||
      selection !== historyGeneration
    ) {
      return false
    }
    updateChatStore((prev) => ({
      messages: mergeHistoryMessages(history.messages, prev.messages),
      historyCursor: history.nextCursor,
      hasOlderHistory: history.hasOlder,
      hasLoadedOlderHistory: true,
      historyError: false,
      isLoadingOlderHistory: false,
    }))
    return history.messages.length > 0
  } catch (error) {
    console.error("Failed to load earlier messages:", error)
    if (
      getChatState().activeSessionId !== sessionId ||
      selection !== historyGeneration
    )
      return false
    updateChatStore({ isLoadingOlderHistory: false })
    toast.error(i18n.t("chat.historyLoadFailed"))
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
    !wsRef ||
    wsRef.readyState !== WebSocket.OPEN
  ) {
    return false
  }

  updateChatStore({
    pendingApproval: { ...pendingApproval, isResponding: true },
  })
  try {
    wsRef.send(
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

export async function switchChatSession(
  sessionId: string,
  title?: string,
  options?: { connect?: boolean },
) {
  if (getChatState().pendingSessionId === sessionId) return
  sessionSelectionRequest?.abort()
  sessionSelectionRequest = undefined
  const selection = ++sessionSelectionGeneration
  if (sessionId === activeSessionIdRef) {
    if (getChatState().pendingSessionId)
      updateChatStore({ pendingSessionId: undefined })
    return
  }

  const request = new AbortController()
  sessionSelectionRequest = request
  try {
    updateChatStore({ pendingSessionId: sessionId })
    const history = await loadSessionHistory(sessionId, request.signal)

    if (selection !== sessionSelectionGeneration) return

    historyGeneration += 1
    disconnectChatInternal({ clearDesiredConnection: false })
    setActiveSession(sessionId, {
      activeSessionTitle: history.title || title,
      messages: history.messages,
      pendingSessionId: undefined,
      ...historyMetadataPatch(history),
      isTyping: false,
      hasHydratedActiveSession: true,
      isHistoryLoading: false,
      contextUsage: history.contextUsage,
      historyCursor: history.nextCursor,
      hasOlderHistory: history.hasOlder,
      hasLoadedOlderHistory: false,
      isLoadingOlderHistory: false,
      historyError: false,
    })

    const shouldConnect = options?.connect !== false
    if (
      shouldConnect &&
      history.conversationKind === "web" &&
      store.get(gatewayAtom).status === "running"
    ) {
      setMaintainConnection(true)
      await connectChat()
    } else if (history.conversationKind !== "web" || !shouldConnect) {
      setMaintainConnection(false)
    }
  } catch (error) {
    if (selection !== sessionSelectionGeneration) return
    updateChatStore({ pendingSessionId: undefined })
    console.error("Failed to load session history:", error)
    toast.error(i18n.t("chat.historyOpenFailed"))
  } finally {
    if (sessionSelectionRequest === request) sessionSelectionRequest = undefined
  }
}

export async function newChatSession(
  projectId?: string,
  agentId?: string,
  options?: { connect?: boolean },
) {
  sessionSelectionRequest?.abort()
  sessionSelectionRequest = undefined
  sessionSelectionGeneration += 1
  historyGeneration += 1
  disconnectChatInternal({ clearDesiredConnection: false })
  setActiveSession(generateSessionId(), {
    activeSessionTitle: undefined,
    messages: [],
    pendingSessionId: undefined,
    isTyping: false,
    hasHydratedActiveSession: true,
    isHistoryLoading: false,
    recentActivities: undefined,
    recentPlan: undefined,
    turnHistory: undefined,
    historyTurn: undefined,
    branches: undefined,
    contextUsage: undefined,
    historyCursor: undefined,
    hasOlderHistory: false,
    hasLoadedOlderHistory: false,
    isLoadingOlderHistory: false,
    historyError: false,
    activeProjectId: projectId || undefined,
    activeAgentId: agentId || undefined,
    activeSessionKey: undefined,
    activeSessionChannel: undefined,
    conversationKind: "web",
  })
  // A fresh chat has no server session until the first message is sent.
  // Keep the generated id out of storage so reloading won't request it.
  clearStoredSessionId()

  if (options?.connect === false) {
    setMaintainConnection(false)
  } else if (store.get(gatewayAtom).status === "running") {
    setMaintainConnection(true)
    await connectChat()
  }
}

export function initializeChatStore() {
  if (initialized) {
    return
  }

  initialized = true
  activeSessionIdRef = getChatState().activeSessionId
  let lastGatewayStatus: GatewayState | null = null

  const syncConnectionWithGateway = (force: boolean = false) => {
    const gatewayStatus = store.get(gatewayAtom).status
    if (!force && gatewayStatus === lastGatewayStatus) {
      return
    }
    lastGatewayStatus = gatewayStatus

    if (
      getChatState().conversationKind &&
      getChatState().conversationKind !== "web"
    ) {
      disconnectChatInternal({ clearDesiredConnection: true })
      return
    }

    if (gatewayStatus === "running") {
      setMaintainConnection(true)
      if (needsActiveSessionHydration()) {
        return
      }
      void connectChat()
      return
    }

    if (gatewayStatus === "stopped" || gatewayStatus === "error") {
      disconnectChatInternal({ clearDesiredConnection: true })
    }
  }

  unsubscribeGateway = store.sub(gatewayAtom, syncConnectionWithGateway)

  if (!readStoredSessionId()) {
    updateChatStore({ hasHydratedActiveSession: true })
    syncConnectionWithGateway(true)
    return
  }

  void hydrateActiveSession().finally(() => {
    if (!initialized) {
      return
    }
    syncConnectionWithGateway(true)
  })
}

export function teardownChatStore() {
  if (sessionSelectionRequest) {
    sessionSelectionGeneration++
    sessionSelectionRequest.abort()
    sessionSelectionRequest = undefined
    updateChatStore({ pendingSessionId: undefined })
  }
  unsubscribeGateway?.()
  unsubscribeGateway = null
  initialized = false
  connectionSuspended = false
  disconnectChat()
}
