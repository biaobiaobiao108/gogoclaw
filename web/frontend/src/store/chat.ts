import { atom, getDefaultStore } from "jotai"
import { atomWithStorage } from "jotai/utils"

import type { ModelInfo } from "@/api/models"
import type { SessionSummary } from "@/api/sessions"
import {
  ASSISTANT_DETAIL_VISIBILITY_STORAGE_KEY,
  type AssistantDetailVisibility,
  assistantDetailVisibilityStorage,
  DEFAULT_ASSISTANT_DETAIL_VISIBILITY,
  shouldShowAssistantMessage,
} from "@/features/chat/detail-visibility"
import {
  getInitialActiveSessionId,
  writeStoredSessionId,
} from "@/features/chat/state"

export interface ChatAttachment {
  clientId?: string
  id?: string
  type: "image" | "audio" | "video" | "file"
  url: string
  filename?: string
  contentType?: string
  persisted?: boolean
  status?: "uploading" | "ready" | "failed"
  error?: string
  file?: File
}

export type ChatFeedbackValue = "up" | "down"

export interface ChatSource {
  title?: string
  url: string
  snippet?: string
}

export interface ChatProjectSource {
  projectId: string
  fileId: string
  filename: string
  locator?: string
  snippet?: string
  contentUrl?: string
}

export interface ChatBranchVersion {
  id: string
  preview: string
  modelName?: string
  createdAt?: string
}

export interface ChatBranchGroup {
  rootMessageId: string
  sessionKey?: string
  activeVersionId: string
  versions: ChatBranchVersion[]
}

export interface ChatDraft {
  input: string
  attachments: ChatAttachment[]
  thinkingLevel?: string
  editingMessageId?: string | null
}

export const chatDraftsAtom = atom<Record<string, ChatDraft>>({})

export interface ChatToolCallFunction {
  name?: string
  arguments?: string
}

export interface ChatToolCallExtraContent {
  toolFeedbackExplanation?: string
}

export interface ChatToolCall {
  id?: string
  type?: string
  function?: ChatToolCallFunction
  extraContent?: ChatToolCallExtraContent
}

export type AssistantMessageKind = "normal" | "thought" | "tool_calls"
export type ChatAuthor =
  "main_bot" | "internal_bot" | "external_participant" | "operator" | "system"
export type MessageDeliveryStatus =
  "sending" | "accepted" | "duplicate" | "failed" | "unknown"

export interface ChatMessage {
  id: string
  turnId?: string
  role: "user" | "assistant"
  author?: ChatAuthor
  authorId?: string
  deliveryScope?: string
  content: string
  timestamp: number | string
  kind?: AssistantMessageKind
  modelName?: string
  attachments?: ChatAttachment[]
  toolCalls?: ChatToolCall[]
  deliveryId?: string
  deliveryStatus?: MessageDeliveryStatus
  deliveryRequest?: { id: string; encoded: string }
  feedback?: ChatFeedbackValue
  sources?: ChatSource[]
  projectSources?: ChatProjectSource[]
}

export interface ContextUsage {
  task_input_tokens?: number
  task_output_tokens?: number
  summary_input_tokens?: number
  summary_output_tokens?: number
  used_tokens: number
  total_tokens: number
  history_tokens?: number
  compress_at_tokens: number
  summarize_at_tokens?: number
  used_percent: number
}

export interface ChatActivity {
  id: string
  kind: string
  status: string
  title: string
  toolCallId?: string
  tool?: string
  detail?: string
  output?: string
  durationMs?: number
  exitCode?: number
  diff?: string
  artifacts?: string[]
  startedAt: string
  completedAt?: string
}

export interface ChatPlanStep {
  text: string
  status: string
}

export interface ChatHistoryTurn {
  turnId: string
  replyTurnId?: string
  status: string
  recoveryTools?: { name: string; outcome: "completed" | "unknown" }[]
}

export interface ChatTurnHistory {
  turnId: string
  status: string
  iteration: number
  plan: ChatPlanStep[]
  activities: ChatActivity[]
}

export interface ChatApproval {
  id: string
  tool: string
  arguments?: Record<string, unknown>
  status?: string
  risk?: string
  createdAt?: number
  expiresAt?: number
  isResponding?: boolean
}

export type ConnectionState =
  "disconnected" | "connecting" | "connected" | "error"

export interface ChatStoreState {
  messages: ChatMessage[]
  connectionState: ConnectionState
  isTyping: boolean
  activeTurn?: {
    turnId: string
    phase: string
    iteration: number
    plan?: { text: string; status: string }[]
    activities?: ChatActivity[]
    activity?: ChatActivity
  }
  recentActivities?: ChatActivity[]
  recentPlan?: ChatPlanStep[]
  turnHistory?: ChatTurnHistory[]
  historyTurn?: ChatHistoryTurn
  pendingApproval?: ChatApproval
  interrupted?: boolean
  activeSessionId: string
  pendingSessionId?: string
  activeSessionTitle?: string
  activeProjectId?: string
  activeAgentId?: string
  activeSessionKey?: string
  activeSessionChannel?: string
  conversationKind?: "web" | "channel" | "work"
  hasHydratedActiveSession: boolean
  isHistoryLoading: boolean
  historyError?: boolean
  isLoadingOlderHistory?: boolean
  historyCursor?: string
  hasOlderHistory?: boolean
  hasLoadedOlderHistory?: boolean
  contextUsage?: ContextUsage
  branches?: ChatBranchGroup[]
  isBranchSwitching?: boolean
  branchSwitchRequestId?: string
}

type ChatStorePatch = Partial<ChatStoreState>

const DEFAULT_CHAT_STATE: ChatStoreState = {
  messages: [],
  connectionState: "disconnected",
  isTyping: false,
  activeSessionId: getInitialActiveSessionId(),
  hasHydratedActiveSession: false,
  isHistoryLoading: false,
  historyError: false,
}

export const chatAtom = atom<ChatStoreState>(DEFAULT_CHAT_STATE)
export const activeSessionTitleAtom = atom(
  (get) => get(chatAtom).activeSessionTitle,
)
export const activeChatProjectIdAtom = atom(
  (get) => get(chatAtom).activeProjectId,
)
export const assistantDetailVisibilityAtom =
  atomWithStorage<AssistantDetailVisibility>(
    ASSISTANT_DETAIL_VISIBILITY_STORAGE_KEY,
    DEFAULT_ASSISTANT_DETAIL_VISIBILITY,
    assistantDetailVisibilityStorage,
    { getOnInit: true },
  )
export const showAssistantDetailsAtom = atom(
  (get) => get(assistantDetailVisibilityAtom) !== "none",
)

const store = getDefaultStore()

export function getChatState() {
  return store.get(chatAtom)
}

export function updateChatStore(
  patch:
    | ChatStorePatch
    | ((prev: ChatStoreState) => ChatStorePatch | ChatStoreState),
) {
  store.set(chatAtom, (prev) => {
    const nextPatch = typeof patch === "function" ? patch(prev) : patch
    const next = { ...prev, ...nextPatch }

    if (next.activeSessionId !== prev.activeSessionId) {
      writeStoredSessionId(next.activeSessionId)
    }

    return next
  })
}

export { shouldShowAssistantMessage, DEFAULT_ASSISTANT_DETAIL_VISIBILITY }
export type { AssistantDetailVisibility }

export interface SessionHistoryCategoryState {
  items: SessionSummary[]
  cursor?: string
  hasMore: boolean
  hasLoaded: boolean
}

export const activeSessionHistoryAtom = atom<SessionHistoryCategoryState>({
  items: [],
  cursor: undefined,
  hasMore: true,
  hasLoaded: false,
})

export const archivedSessionHistoryAtom = atom<SessionHistoryCategoryState>({
  items: [],
  cursor: undefined,
  hasMore: true,
  hasLoaded: false,
})

export interface ChatModelsState {
  modelList: ModelInfo[]
  defaultModelName: string
  hasLoaded: boolean
}

export const chatModelsAtom = atom<ChatModelsState>({
  modelList: [],
  defaultModelName: "",
  hasLoaded: false,
})
