import { getDefaultStore } from "jotai"

import {
  type ChatStoreState,
  getChatState,
  updateChatStore,
} from "@/store/chat"

// Shared mutable runtime state for the chat controller modules. The
// controller implementation is split across controller-history,
// controller-connection, controller-send and controller-session; all of
// them read and write this single object instead of module-level lets.
export const chatStore = getDefaultStore()

export const controllerState = {
  wsRef: null as WebSocket | null,
  isConnecting: false,
  msgIdCounter: 0,
  activeSessionIdRef: getChatState().activeSessionId,
  initialized: false,
  unsubscribeGateway: null as (() => void) | null,
  hydratePromise: null as Promise<void> | null,
  turnStatusTimer: null as number | null,
  sessionSelectionGeneration: 0,
  sessionSelectionRequest: undefined as AbortController | undefined,
  historyGeneration: 0,
  historyRefreshGeneration: 0,
  pendingStatusWatchUntil: 0,
  branchRequestCounter: 0,
  branchSwitchTimer: null as number | null,
  pendingOptimisticActions: new Map<string, () => void>(),
}

export function setActiveSession(
  sessionId: string,
  patch: Partial<ChatStoreState>,
) {
  controllerState.pendingOptimisticActions.clear()
  controllerState.activeSessionIdRef = sessionId
  updateChatStore({ ...patch, activeSessionId: sessionId })
}

export function clearBranchSwitchTimer() {
  if (controllerState.branchSwitchTimer !== null) {
    window.clearTimeout(controllerState.branchSwitchTimer)
    controllerState.branchSwitchTimer = null
  }
}
