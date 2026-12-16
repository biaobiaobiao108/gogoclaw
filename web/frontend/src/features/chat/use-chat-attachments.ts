import type { TFunction } from "i18next"
import {
  type ChangeEvent,
  type ClipboardEvent,
  type DragEvent,
  type RefObject,
  useEffect,
  useRef,
  useState,
} from "react"

import { deleteSessionAttachment } from "@/api/sessions"
import { getCachedUploadLimit } from "@/components/chat/chat-upload-limit"
import {
  getTransferredFiles,
  hasFileTransfer,
  releaseAttachmentPreview,
  retryChatAttachment,
  uploadChatAttachments,
} from "@/features/chat/image-input"
import type { ChatAttachment } from "@/store/chat"

interface UseChatAttachmentsOptions {
  activeSessionId: string
  attachments: ChatAttachment[]
  setAttachments: (
    update:
      ChatAttachment[] | ((previous: ChatAttachment[]) => ChatAttachment[]),
  ) => void
  canInput: boolean
  t: TFunction
}

interface UseChatAttachmentsResult {
  fileInputRef: RefObject<HTMLInputElement | null>
  isDragActive: boolean
  discardAttachments: (attachments: ChatAttachment[]) => void
  handleAddAttachments: () => void
  handleRemoveAttachment: (index: number) => void
  handleRetryAttachment: (index: number) => void
  handleImageSelection: (event: ChangeEvent<HTMLInputElement>) => Promise<void>
  handleComposerPaste: (
    event: ClipboardEvent<HTMLTextAreaElement>,
  ) => Promise<void>
  handleComposerDragEnter: (event: DragEvent<HTMLDivElement>) => void
  handleComposerDragLeave: (event: DragEvent<HTMLDivElement>) => void
  handleComposerDragOver: (event: DragEvent<HTMLDivElement>) => void
  handleComposerDrop: (event: DragEvent<HTMLDivElement>) => Promise<void>
}

export function useChatAttachments({
  activeSessionId,
  attachments,
  setAttachments,
  canInput,
  t,
}: UseChatAttachmentsOptions): UseChatAttachmentsResult {
  const fileInputRef = useRef<HTMLInputElement>(null)
  const dragDepthRef = useRef(0)
  const [isDragActive, setIsDragActive] = useState(false)
  const [maxAttachmentSize, setMaxAttachmentSize] = useState(
    () => 20 * 1024 * 1024,
  )

  useEffect(() => {
    let cancelled = false
    void getCachedUploadLimit().then((limit) => {
      if (!cancelled) setMaxAttachmentSize(limit)
    })
    return () => {
      cancelled = true
    }
  }, [])

  useEffect(() => {
    const preventFileNavigation = (event: globalThis.DragEvent) => {
      if (Array.from(event.dataTransfer?.types ?? []).includes("Files")) {
        event.preventDefault()
      }
    }
    window.addEventListener("dragover", preventFileNavigation)
    window.addEventListener("drop", preventFileNavigation)
    return () => {
      window.removeEventListener("dragover", preventFileNavigation)
      window.removeEventListener("drop", preventFileNavigation)
    }
  }, [])

  const discardAttachments = (items: ChatAttachment[]) => {
    for (const attachment of items) {
      releaseAttachmentPreview(attachment)
      if (attachment.id && !attachment.persisted) {
        void deleteSessionAttachment(activeSessionId, attachment.id).catch(
          (error) => {
            console.warn("Failed to delete discarded attachment:", error)
          },
        )
      }
    }
  }

  const appendFiles = async (files: readonly File[]) => {
    if (!canInput || files.length === 0) return

    const sessionId = activeSessionId
    await uploadChatAttachments({
      files,
      sessionId,
      maxAttachmentSize,
      t,
      onAttachment: (attachment) => {
        setAttachments((previous) => {
          const index = previous.findIndex(
            (item) => item.clientId && item.clientId === attachment.clientId,
          )
          if (index < 0) {
            if (attachment.status === "uploading") {
              return [...previous, attachment]
            }
            if (attachment.id && !attachment.persisted) {
              void deleteSessionAttachment(sessionId, attachment.id).catch(
                (error) => {
                  console.warn("Failed to delete discarded attachment:", error)
                },
              )
            }
            return previous
          }
          const next = [...previous]
          next[index] = attachment
          return next
        })
      },
    })
  }

  const resetDragState = () => {
    dragDepthRef.current = 0
    setIsDragActive(false)
  }

  return {
    fileInputRef,
    isDragActive,
    discardAttachments,
    handleAddAttachments: () => {
      if (canInput) fileInputRef.current?.click()
    },
    handleRemoveAttachment: (index) => {
      const attachment = attachments[index]
      if (attachment) discardAttachments([attachment])
      setAttachments((previous) =>
        previous.filter((_, itemIndex) => itemIndex !== index),
      )
    },
    handleRetryAttachment: (index) => {
      const attachment = attachments[index]
      if (!attachment) return
      void retryChatAttachment({
        attachment,
        sessionId: activeSessionId,
        maxAttachmentSize,
        t,
        onAttachment: (next) => {
          setAttachments((previous) =>
            previous.map((item) =>
              item.clientId === next.clientId ? next : item,
            ),
          )
        },
      })
    },
    handleImageSelection: async (event) => {
      const files = Array.from(event.target.files ?? [])
      event.target.value = ""
      if (files.length > 0) await appendFiles(files)
    },
    handleComposerPaste: async (event) => {
      const files = getTransferredFiles(event.clipboardData)
      if (files.length > 0) await appendFiles(files)
    },
    handleComposerDragEnter: (event) => {
      if (!hasFileTransfer(event.dataTransfer)) return
      event.preventDefault()
      if (!canInput) return
      dragDepthRef.current += 1
      setIsDragActive(true)
    },
    handleComposerDragLeave: (event) => {
      if (!hasFileTransfer(event.dataTransfer)) return
      event.preventDefault()
      if (!canInput) {
        resetDragState()
        return
      }
      dragDepthRef.current = Math.max(0, dragDepthRef.current - 1)
      if (dragDepthRef.current === 0) setIsDragActive(false)
    },
    handleComposerDragOver: (event) => {
      if (!hasFileTransfer(event.dataTransfer)) return
      event.preventDefault()
      event.dataTransfer.dropEffect = canInput ? "copy" : "none"
    },
    handleComposerDrop: async (event) => {
      if (!hasFileTransfer(event.dataTransfer)) return
      event.preventDefault()
      const files = getTransferredFiles(event.dataTransfer)
      resetDragState()
      if (canInput && files.length > 0) await appendFiles(files)
    },
  }
}
