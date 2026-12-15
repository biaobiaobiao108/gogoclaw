import { toast } from "sonner"

import { controllerState } from "@/features/chat/controller-state"
import {
  historyMetadataPatch,
  loadOlderSessionHistory,
  loadSessionHistory,
  mergeHistoryMessages,
  refreshPaginatedMessages,
} from "@/features/chat/history"
import { readStoredSessionId } from "@/features/chat/state"
import i18n from "@/i18n"
import { getChatState, updateChatStore } from "@/store/chat"

export function needsActiveSessionHydration(): boolean {
  const state = getChatState()
  const storedSessionId = readStoredSessionId()

  return Boolean(
    storedSessionId &&
    storedSessionId === state.activeSessionId &&
    !state.hasHydratedActiveSession,
  )
}

export async function hydrateActiveSession({
  force = false,
}: { force?: boolean } = {}) {
  if (controllerState.hydratePromise) {
    return controllerState.hydratePromise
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
  controllerState.hydratePromise = loadSessionHistory(storedSessionId)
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
      controllerState.hydratePromise = null
    })

  return controllerState.hydratePromise
}

export function retryActiveSessionHistory() {
  return hydrateActiveSession({ force: true })
}

export async function refreshActiveSessionHistory(
  sessionId?: string,
  replaceHistory = false,
) {
  const expectedSessionId = sessionId ?? controllerState.activeSessionIdRef
  const selection = controllerState.sessionSelectionGeneration
  const refresh = ++controllerState.historyRefreshGeneration
  if (replaceHistory) {
    controllerState.historyGeneration += 1
    updateChatStore({ isLoadingOlderHistory: false })
  }
  const initialState = getChatState()
  try {
    const history = await loadSessionHistory(expectedSessionId)
    const current = getChatState()
    if (
      current.activeSessionId !== expectedSessionId ||
      selection !== controllerState.sessionSelectionGeneration ||
      refresh !== controllerState.historyRefreshGeneration ||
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
  const selection = controllerState.historyGeneration
  const cursor = state.historyCursor
  updateChatStore({ isLoadingOlderHistory: true })
  try {
    const history = await loadOlderSessionHistory(sessionId, cursor)
    if (
      getChatState().activeSessionId !== sessionId ||
      selection !== controllerState.historyGeneration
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
      selection !== controllerState.historyGeneration
    )
      return false
    updateChatStore({ isLoadingOlderHistory: false })
    toast.error(i18n.t("chat.historyLoadFailed"))
    return false
  }
}
