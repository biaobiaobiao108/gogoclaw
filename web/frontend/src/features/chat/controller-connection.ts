import {
  connectionGeneration,
  invalidateConnectionGeneration,
  nextConnectionGeneration,
  reconnectAttemptCount,
  resetReconnectAttempts,
  scheduleReconnect as scheduleChatReconnect,
  setMaintainConnection,
} from "@/features/chat/chat-connection"
import {
  hydrateActiveSession,
  needsActiveSessionHydration,
  refreshActiveSessionHistory,
} from "@/features/chat/controller-history"
import {
  chatStore,
  clearBranchSwitchTimer,
  controllerState,
} from "@/features/chat/controller-state"
import {
  hasUnconfirmedEdit,
  historyMetadataPatch,
  loadSessionHistory,
  mergeHistoryMessages,
} from "@/features/chat/history"
import { handlePicoMessage, type PicoMessage } from "@/features/chat/protocol"
import { readStoredSessionId } from "@/features/chat/state"
import { invalidateSocket, isCurrentSocket } from "@/features/chat/websocket"
import { getChatState, updateChatStore } from "@/store/chat"
import { gatewayAtom, type GatewayState } from "@/store/gateway"

function scheduleReconnect(generation: number, sessionId: string) {
  scheduleChatReconnect(
    generation,
    sessionId,
    (candidate) => candidate === controllerState.activeSessionIdRef,
    () => chatStore.get(gatewayAtom).status === "running",
    () => void connectChat(),
  )
}

export function disconnectChatInternal({
  clearDesiredConnection,
}: {
  clearDesiredConnection: boolean
}) {
  invalidateConnectionGeneration()
  if (controllerState.turnStatusTimer !== null) {
    window.clearInterval(controllerState.turnStatusTimer)
    controllerState.turnStatusTimer = null
  }
  clearBranchSwitchTimer()
  controllerState.pendingStatusWatchUntil = 0

  if (clearDesiredConnection) {
    setMaintainConnection(false)
  }

  const socket = controllerState.wsRef
  controllerState.wsRef = null
  controllerState.isConnecting = false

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
  if (
    chatStore.get(gatewayAtom).status !== "running" ||
    needsActiveSessionHydration()
  ) {
    return
  }

  if (
    controllerState.isConnecting ||
    (controllerState.wsRef &&
      (controllerState.wsRef.readyState === WebSocket.OPEN ||
        controllerState.wsRef.readyState === WebSocket.CONNECTING))
  ) {
    return
  }

  const generation = nextConnectionGeneration()
  controllerState.isConnecting = true
  updateChatStore({ connectionState: "connecting" })

  try {
    const sessionId = controllerState.activeSessionIdRef

    if (generation !== connectionGeneration()) {
      controllerState.isConnecting = false
      return
    }

    const wsScheme = window.location.protocol === "https:" ? "wss:" : "ws:"
    const wsUrl = `${wsScheme}//${window.location.host}/pico/ws`
    const url = `${wsUrl}?session_id=${encodeURIComponent(sessionId)}`
    const socket = new WebSocket(url)
    let checkedInitialCompletion = false

    if (generation !== connectionGeneration()) {
      controllerState.isConnecting = false
      invalidateSocket(socket)
      return
    }

    socket.onopen = () => {
      if (
        !isCurrentSocket({
          socket,
          currentSocket: controllerState.wsRef,
          generation,
          currentGeneration: connectionGeneration(),
          sessionId,
          currentSessionId: controllerState.activeSessionIdRef,
        })
      ) {
        return
      }
      updateChatStore({ connectionState: "connected" })
      controllerState.isConnecting = false
      let firstStatusRequest = true
      const requestTurnStatus = () => {
        const state = getChatState()
        const activeWork =
          Boolean(state.activeTurn) ||
          state.isTyping ||
          Date.now() < controllerState.pendingStatusWatchUntil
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
      controllerState.turnStatusTimer = window.setInterval(
        requestTurnStatus,
        2000,
      )
      const reconnected = reconnectAttemptCount() > 0
      resetReconnectAttempts()
      // Reconcile messages produced while the socket was disconnected.
      if (reconnected)
        void loadSessionHistory(sessionId)
          .then((history) => {
            if (
              !isCurrentSocket({
                socket,
                currentSocket: controllerState.wsRef,
                generation,
                currentGeneration: connectionGeneration(),
                sessionId,
                currentSessionId: controllerState.activeSessionIdRef,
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
          currentSocket: controllerState.wsRef,
          generation,
          currentGeneration: connectionGeneration(),
          sessionId,
          currentSessionId: controllerState.activeSessionIdRef,
        })
      ) {
        return
      }

      try {
        const message = JSON.parse(event.data) as PicoMessage
        const previousState = getChatState()
        const wasActive =
          Boolean(previousState.activeTurn) || previousState.isTyping
        const hadPendingOptimisticAction =
          controllerState.pendingOptimisticActions.size > 0
        const deliveryId = handlePicoMessage(message, sessionId, {
          onBranchUpdated: () => {
            clearBranchSwitchTimer()
            void refreshActiveSessionHistory(sessionId, true)
          },
          onRequestError: (requestId) => {
            if (requestId.startsWith("branch-")) clearBranchSwitchTimer()
            const restore =
              controllerState.pendingOptimisticActions.get(requestId)
            if (!restore) return
            restore()
            controllerState.pendingOptimisticActions.delete(requestId)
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
              (Date.now() < controllerState.pendingStatusWatchUntil &&
                completionChanged)
            if (settledWork) controllerState.pendingStatusWatchUntil = 0
            controllerState.pendingOptimisticActions.clear()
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
          controllerState.pendingOptimisticActions.delete(
            String(message.payload.request_id),
          )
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
          currentSocket: controllerState.wsRef,
          generation,
          currentGeneration: connectionGeneration(),
          sessionId,
          currentSessionId: controllerState.activeSessionIdRef,
        })
      ) {
        return
      }
      controllerState.wsRef = null
      controllerState.isConnecting = false
      if (controllerState.turnStatusTimer !== null) {
        window.clearInterval(controllerState.turnStatusTimer)
        controllerState.turnStatusTimer = null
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
          currentSocket: controllerState.wsRef,
          generation,
          currentGeneration: connectionGeneration(),
          sessionId,
          currentSessionId: controllerState.activeSessionIdRef,
        })
      ) {
        return
      }
      controllerState.isConnecting = false
      updateChatStore({ connectionState: "error" })
      scheduleReconnect(generation, sessionId)
    }

    controllerState.wsRef = socket
  } catch (error) {
    if (generation !== connectionGeneration()) {
      controllerState.isConnecting = false
      return
    }
    console.error("Failed to connect to pico:", error)
    updateChatStore({ connectionState: "error" })
    controllerState.isConnecting = false
    scheduleReconnect(generation, controllerState.activeSessionIdRef)
  }
}

export function disconnectChat() {
  disconnectChatInternal({ clearDesiredConnection: true })
}

export function initializeChatStore() {
  if (controllerState.initialized) {
    return
  }

  controllerState.initialized = true
  controllerState.activeSessionIdRef = getChatState().activeSessionId
  let lastGatewayStatus: GatewayState | null = null

  const syncConnectionWithGateway = (force: boolean = false) => {
    const gatewayStatus = chatStore.get(gatewayAtom).status
    if (!force && gatewayStatus === lastGatewayStatus) {
      return
    }
    lastGatewayStatus = gatewayStatus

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

  controllerState.unsubscribeGateway = chatStore.sub(
    gatewayAtom,
    syncConnectionWithGateway,
  )

  if (!readStoredSessionId()) {
    updateChatStore({ hasHydratedActiveSession: true })
    syncConnectionWithGateway(true)
    return
  }

  void hydrateActiveSession().finally(() => {
    if (!controllerState.initialized) {
      return
    }
    syncConnectionWithGateway(true)
  })
}

export function teardownChatStore() {
  if (controllerState.sessionSelectionRequest) {
    controllerState.sessionSelectionGeneration++
    controllerState.sessionSelectionRequest.abort()
    controllerState.sessionSelectionRequest = undefined
    updateChatStore({ pendingSessionId: undefined })
  }
  controllerState.unsubscribeGateway?.()
  controllerState.unsubscribeGateway = null
  controllerState.initialized = false
  disconnectChat()
}
