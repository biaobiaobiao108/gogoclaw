import { toast } from "sonner"

import { setSessionFeedback } from "@/api/sessions"
import i18n from "@/i18n"
import {
  type ChatFeedbackValue,
  getChatState,
  updateChatStore,
} from "@/store/chat"

const feedbackSequences = new Map<string, number>()
const feedbackWriteChains = new Map<string, Promise<void>>()

export async function saveMessageFeedback(
  messageId: string,
  value: ChatFeedbackValue,
) {
  const sessionId = getChatState().activeSessionId
  const message = getChatState().messages.find((item) => item.id === messageId)
  if (!message) return
  const nextValue = message.feedback === value ? undefined : value
  const previousValue = message.feedback
  const sequence = (feedbackSequences.get(messageId) ?? 0) + 1
  feedbackSequences.set(messageId, sequence)
  updateChatStore((prev) => ({
    messages: prev.messages.map((item) =>
      item.id === messageId ? { ...item, feedback: nextValue } : item,
    ),
  }))
  const previousWrite = feedbackWriteChains.get(messageId) ?? Promise.resolve()
  const write = previousWrite
    .catch(() => undefined)
    .then(() => setSessionFeedback(sessionId, messageId, nextValue ?? ""))
  feedbackWriteChains.set(messageId, write)
  try {
    await write
  } catch (error) {
    console.error("Failed to save message feedback:", error)
    if (feedbackSequences.get(messageId) === sequence) {
      updateChatStore((prev) => ({
        messages: prev.messages.map((item) =>
          item.id === messageId ? { ...item, feedback: previousValue } : item,
        ),
      }))
    }
    if (feedbackSequences.get(messageId) === sequence) {
      toast.error(i18n.t("chat.feedbackSaveFailed"))
    }
  } finally {
    if (feedbackWriteChains.get(messageId) === write) {
      feedbackWriteChains.delete(messageId)
      feedbackSequences.delete(messageId)
    }
  }
}
