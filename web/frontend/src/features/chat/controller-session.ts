import { toast } from "sonner"

import { setMaintainConnection } from "@/features/chat/chat-connection"
import {
  connectChat,
  disconnectChatInternal,
} from "@/features/chat/controller-connection"
import {
  chatStore,
  clearBranchSwitchTimer,
  controllerState,
  setActiveSession,
} from "@/features/chat/controller-state"
import {
  historyMetadataPatch,
  loadSessionHistory,
} from "@/features/chat/history"
import { generateSessionId } from "@/features/chat/state"
import i18n from "@/i18n"
import { getChatState, updateChatStore } from "@/store/chat"
import { gatewayAtom } from "@/store/gateway"

export function selectChatBranch(branchId: string) {
  if (
    !controllerState.wsRef ||
    controllerState.wsRef.readyState !== WebSocket.OPEN
  ) {
    toast.error(i18n.t("chat.branchSwitchFailed"))
    return false
  }
  const state = getChatState()
  if (state.isBranchSwitching) return false
  if (state.activeTurn || state.isTyping) {
    toast.error(i18n.t("chat.branchBusy"))
    return false
  }
  const requestId = `branch-${++controllerState.branchRequestCounter}-${Date.now()}`
  clearBranchSwitchTimer()
  updateChatStore({
    isBranchSwitching: true,
    branchSwitchRequestId: requestId,
  })
  try {
    controllerState.wsRef.send(
      JSON.stringify({
        type: "branch.select",
        id: requestId,
        payload: { branch_id: branchId },
      }),
    )
    controllerState.branchSwitchTimer = window.setTimeout(() => {
      controllerState.branchSwitchTimer = null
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

export async function switchChatSession(sessionId: string, title?: string) {
  if (getChatState().pendingSessionId === sessionId) return
  controllerState.sessionSelectionRequest?.abort()
  controllerState.sessionSelectionRequest = undefined
  const selection = ++controllerState.sessionSelectionGeneration
  if (sessionId === controllerState.activeSessionIdRef) {
    if (getChatState().pendingSessionId)
      updateChatStore({ pendingSessionId: undefined })
    return
  }

  const request = new AbortController()
  controllerState.sessionSelectionRequest = request
  try {
    updateChatStore({ pendingSessionId: sessionId })
    const history = await loadSessionHistory(sessionId, request.signal)

    if (selection !== controllerState.sessionSelectionGeneration) return

    controllerState.historyGeneration += 1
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

    if (chatStore.get(gatewayAtom).status === "running") {
      setMaintainConnection(true)
      await connectChat()
    }
  } catch (error) {
    if (selection !== controllerState.sessionSelectionGeneration) return
    updateChatStore({ pendingSessionId: undefined })
    console.error("Failed to load session history:", error)
    toast.error(i18n.t("chat.historyOpenFailed"))
  } finally {
    if (controllerState.sessionSelectionRequest === request)
      controllerState.sessionSelectionRequest = undefined
  }
}

export async function newChatSession(projectId?: string) {
  controllerState.sessionSelectionRequest?.abort()
  controllerState.sessionSelectionRequest = undefined
  controllerState.sessionSelectionGeneration += 1
  controllerState.historyGeneration += 1
  disconnectChatInternal({ clearDesiredConnection: false })
  setActiveSession(generateSessionId(), {
    activeSessionTitle: undefined,
    activeSessionProjectName: undefined,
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
  })

  if (chatStore.get(gatewayAtom).status === "running") {
    setMaintainConnection(true)
    await connectChat()
  }
}
