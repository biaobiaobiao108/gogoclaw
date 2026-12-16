import { useAtom } from "jotai"

import {
  type ChatAttachment,
  type ChatDraft,
  chatDraftsAtom,
} from "@/store/chat"

export function useChatDraft(activeSessionId: string) {
  const [drafts, setDrafts] = useAtom(chatDraftsAtom)
  const currentDraft = drafts[activeSessionId]
  const input = currentDraft?.input ?? ""
  const attachments = currentDraft?.attachments ?? []
  const thinkingLevel = currentDraft?.thinkingLevel ?? ""
  const editingMessageId = currentDraft?.editingMessageId ?? null

  const updateDraft = (
    sessionId: string,
    update: (draft: ChatDraft) => ChatDraft,
  ) => {
    setDrafts((previous) => {
      const next = { ...previous }
      const current = previous[sessionId] ?? { input: "", attachments: [] }
      const draft = update(current)
      if (
        !draft.input &&
        draft.attachments.length === 0 &&
        !draft.thinkingLevel &&
        !draft.editingMessageId
      ) {
        delete next[sessionId]
      } else {
        next[sessionId] = draft
      }
      return next
    })
  }

  const setInput = (value: string) =>
    updateDraft(activeSessionId, (draft) => ({ ...draft, input: value }))
  const setAttachments = (
    update:
      ChatAttachment[] | ((previous: ChatAttachment[]) => ChatAttachment[]),
  ) =>
    updateDraft(activeSessionId, (draft) => ({
      ...draft,
      attachments:
        typeof update === "function" ? update(draft.attachments) : update,
    }))
  const setThinkingLevel = (value: string) =>
    updateDraft(activeSessionId, (draft) => ({
      ...draft,
      thinkingLevel: value,
    }))
  const setEditingMessageId = (value: string | null) =>
    updateDraft(activeSessionId, (draft) => ({
      ...draft,
      editingMessageId: value,
    }))

  return {
    input,
    attachments,
    thinkingLevel,
    editingMessageId,
    setInput,
    setAttachments,
    setThinkingLevel,
    setEditingMessageId,
  }
}
