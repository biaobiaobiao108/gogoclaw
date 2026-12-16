import {
  IconAlertTriangle,
  IconArrowUp,
  IconFile,
  IconLoader2,
  IconPaperclip,
  IconPlayerStopFilled,
  IconRefresh,
  IconX,
} from "@tabler/icons-react"
import {
  type ClipboardEvent as ReactClipboardEvent,
  type DragEvent as ReactDragEvent,
  type KeyboardEvent as ReactKeyboardEvent,
  useRef,
} from "react"
import { useTranslation } from "react-i18next"
import TextareaAutosize from "react-textarea-autosize"

import { ContextUsageRing } from "@/components/chat/context-usage-ring"
import { Button } from "@/components/ui/button"
import { cn } from "@/lib/utils"
import type { ChatAttachment, ContextUsage } from "@/store/chat"

export type ChatInputDisabledReason =
  | "gatewayUnknown"
  | "gatewayStarting"
  | "gatewayRestarting"
  | "gatewayStopping"
  | "gatewayStopped"
  | "gatewayError"
  | "websocketConnecting"
  | "websocketDisconnected"
  | "websocketError"
  | "noDefaultModel"
  | "modelsLoading"
  | "modelsError"

interface ChatComposerProps {
  textareaRef?: React.Ref<HTMLTextAreaElement>
  input: string
  attachments: ChatAttachment[]
  onInputChange: (value: string) => void
  onAddAttachments: () => void
  onPaste: (event: ReactClipboardEvent<HTMLTextAreaElement>) => void
  onDragEnter: (event: ReactDragEvent<HTMLDivElement>) => void
  onDragLeave: (event: ReactDragEvent<HTMLDivElement>) => void
  onDragOver: (event: ReactDragEvent<HTMLDivElement>) => void
  onDrop: (event: ReactDragEvent<HTMLDivElement>) => void
  onRemoveAttachment: (index: number) => void
  onRetryAttachment: (index: number) => void
  onSend: () => void
  onStop: () => void
  isRunning: boolean
  onContextDetail?: () => void
  inputDisabledReason: ChatInputDisabledReason | null
  canSend: boolean
  isDragActive: boolean
  contextUsage?: ContextUsage
  thinkingLevel: string
  onThinkingLevelChange: (value: string) => void
  editing?: boolean
  onCancelEdit?: () => void
}

export function ChatComposer({
  textareaRef,
  input,
  attachments,
  onInputChange,
  onAddAttachments,
  onPaste,
  onDragEnter,
  onDragLeave,
  onDragOver,
  onDrop,
  onRemoveAttachment,
  onRetryAttachment,
  onSend,
  onStop,
  isRunning,
  onContextDetail,
  inputDisabledReason,
  canSend,
  isDragActive,
  contextUsage,
  thinkingLevel,
  onThinkingLevelChange,
  editing = false,
  onCancelEdit,
}: ChatComposerProps) {
  const { t } = useTranslation()
  const canInput = inputDisabledReason === null
  const composingRef = useRef(false)
  const disabledMessage =
    inputDisabledReason === null
      ? null
      : t(`chat.disabledPlaceholder.${inputDisabledReason}`)
  const placeholder =
    disabledMessage ??
    t(isRunning ? "chat.steeringPlaceholder" : "chat.placeholder")

  const handleKeyDown = (e: ReactKeyboardEvent<HTMLTextAreaElement>) => {
    const nativeEvent = e.nativeEvent as Event & {
      isComposing?: boolean
      keyCode?: number
    }
    if (
      composingRef.current ||
      nativeEvent.isComposing ||
      nativeEvent.keyCode === 229
    ) {
      return
    }
    if (e.key === "Enter" && !e.shiftKey) {
      e.preventDefault()
      onSend()
    }
  }

  return (
    <div className="pointer-events-none relative z-20 shrink-0 px-4 pb-3 md:px-8">
      <div className="pointer-events-auto mx-auto flex w-full max-w-3xl flex-col">
        <div
          data-chat-dropzone
          className={cn(
            "border-border focus-within:border-input relative flex w-full flex-col rounded-[var(--radius-chat-composer)] border bg-[var(--chat-composer)] transition-[background-color,border-color] duration-150 ease-out",
            isDragActive &&
              "border-accent/80 bg-accent/5 ring-accent/20 ring-2",
          )}
          onDragEnter={onDragEnter}
          onDragLeave={onDragLeave}
          onDragOver={onDragOver}
          onDrop={onDrop}
        >
          {isDragActive && (
            <div className="border-ring bg-card/95 pointer-events-none absolute inset-0 z-10 flex items-center justify-center rounded-[var(--radius-chat-composer)] border-2 border-dashed">
              <div className="text-foreground font-mono text-xs font-medium">
                {t("chat.dropAttachmentsActive")}
              </div>
            </div>
          )}

          {editing && (
            <div className="border-border/40 flex items-center justify-between gap-3 border-b px-4 py-2 text-xs">
              <span className="text-muted-foreground">
                {t("chat.editingMessage")}
              </span>
              <button
                type="button"
                className="text-muted-foreground hover:text-foreground rounded-sm px-1 py-0.5 underline underline-offset-2"
                onClick={onCancelEdit}
              >
                {t("chat.cancelEdit")}
              </button>
            </div>
          )}

          {attachments.length > 0 && (
            <div className="border-border/40 flex flex-wrap gap-2 border-b p-3">
              {attachments.map((attachment, index) => (
                <div
                  key={`${attachment.url}-${index}`}
                  className="bg-muted border-border relative flex max-w-[240px] items-center gap-2 overflow-hidden rounded-md border px-2.5 py-2"
                >
                  {attachment.type === "image" && attachment.url ? (
                    <img
                      src={attachment.url}
                      alt={attachment.filename || t("chat.uploadedImage")}
                      className="size-9 shrink-0 rounded-sm object-cover"
                    />
                  ) : (
                    <span className="bg-background flex size-9 shrink-0 items-center justify-center rounded-sm">
                      <IconFile className="text-muted-foreground size-4" />
                    </span>
                  )}
                  <span className="min-w-0 flex-1">
                    <span className="block truncate text-xs">
                      {attachment.filename || t("chat.attachmentFallback")}
                    </span>
                    <span className="text-muted-foreground flex items-center gap-1 text-xs">
                      {attachment.status === "uploading" && (
                        <>
                          <IconLoader2 className="size-3 animate-spin" />
                          {t("chat.uploadingAttachment")}
                        </>
                      )}
                      {attachment.status === "failed" && (
                        <>
                          <IconAlertTriangle className="text-destructive size-3" />
                          {t("chat.attachmentFailed")}
                        </>
                      )}
                      {attachment.status !== "uploading" &&
                        attachment.status !== "failed" &&
                        attachment.type.toUpperCase()}
                    </span>
                  </span>
                  {attachment.status === "failed" && (
                    <button
                      type="button"
                      onClick={() => onRetryAttachment(index)}
                      className="text-muted-foreground hover:text-foreground inline-flex size-6 shrink-0 items-center justify-center rounded-full"
                      aria-label={t("chat.retryAttachment")}
                    >
                      <IconRefresh className="size-3" />
                    </button>
                  )}
                  <button
                    type="button"
                    onClick={() => onRemoveAttachment(index)}
                    className="bg-card text-foreground hover:bg-secondary focus-visible:ring-ring inline-flex size-6 shrink-0 items-center justify-center rounded-[var(--radius)] border focus-visible:ring-2 focus-visible:outline-none"
                    aria-label={t("chat.removeAttachment")}
                  >
                    <IconX className="size-2.5" />
                  </button>
                </div>
              ))}
            </div>
          )}

          <TextareaAutosize
            ref={textareaRef}
            value={input}
            onChange={(e) => onInputChange(e.target.value)}
            onCompositionStart={() => {
              composingRef.current = true
            }}
            onCompositionEnd={() => {
              composingRef.current = false
            }}
            onPaste={onPaste}
            onKeyDown={handleKeyDown}
            placeholder={placeholder}
            disabled={!canInput}
            className={cn(
              "placeholder:text-muted-foreground max-h-[220px] min-h-[48px] resize-none border-0 bg-transparent px-5 pt-3.5 pb-2 text-base leading-relaxed shadow-none focus-visible:outline-none dark:bg-transparent",
              !canInput && "text-muted-foreground cursor-not-allowed",
            )}
            minRows={1}
            maxRows={8}
          />

          <div className="flex items-center justify-between px-3 pb-2.5">
            <div className="flex items-center gap-1.5">
              <Button
                type="button"
                variant="ghost"
                size="icon"
                className="text-muted-foreground hover:text-foreground rounded-full"
                onClick={onAddAttachments}
                disabled={!canInput}
                aria-label={t("chat.attachFile")}
              >
                <IconPaperclip className="size-4" />
              </Button>
            </div>

            <div className="flex items-center gap-2">
              <label className="text-muted-foreground flex items-center gap-1.5 text-xs">
                <span className="whitespace-nowrap">
                  {t("chat.thinkingLevel")}
                </span>
                <select
                  value={thinkingLevel}
                  onChange={(event) =>
                    onThinkingLevelChange(event.target.value)
                  }
                  disabled={!canInput}
                  className="text-foreground bg-transparent text-xs outline-none disabled:opacity-50"
                  aria-label={t("chat.thinkingLevel")}
                >
                  <option value="">{t("chat.thinkingLevels.default")}</option>
                  <option value="adaptive">
                    {t("chat.thinkingLevels.adaptive")}
                  </option>
                  <option value="off">{t("chat.thinkingLevels.off")}</option>
                  <option value="low">{t("chat.thinkingLevels.low")}</option>
                  <option value="medium">
                    {t("chat.thinkingLevels.medium")}
                  </option>
                  <option value="high">{t("chat.thinkingLevels.high")}</option>
                  <option value="xhigh">
                    {t("chat.thinkingLevels.xhigh")}
                  </option>
                </select>
              </label>
              {contextUsage && (
                <ContextUsageRing
                  usage={contextUsage}
                  onDetailClick={onContextDetail}
                />
              )}
              {!canInput ? (
                <button
                  type="button"
                  disabled
                  aria-label={t("chat.sendMessage")}
                  className="bg-muted text-muted-foreground/35 flex size-8 cursor-not-allowed items-center justify-center rounded-full [@media(pointer:coarse)]:size-11"
                >
                  <IconArrowUp className="size-4 stroke-[2.5]" />
                </button>
              ) : isRunning ? (
                <>
                  <button
                    type="button"
                    onClick={onStop}
                    className={cn(
                      "flex size-8 items-center justify-center rounded-full [@media(pointer:coarse)]:size-11",
                      canSend
                        ? "bg-muted hover:bg-secondary text-foreground cursor-pointer"
                        : "bg-primary text-primary-foreground hover:bg-primary/88",
                    )}
                    aria-label={t("chat.stopTask")}
                  >
                    <IconPlayerStopFilled className="size-3.5" />
                  </button>
                  {canSend && (
                    <button
                      type="button"
                      onClick={onSend}
                      aria-label={t("chat.steeringInstruction")}
                      className="bg-primary text-primary-foreground hover:bg-primary/88 flex size-8 cursor-pointer items-center justify-center rounded-full [@media(pointer:coarse)]:size-11"
                    >
                      <IconArrowUp className="size-4 stroke-[2.5]" />
                    </button>
                  )}
                </>
              ) : (
                <button
                  type="button"
                  onClick={onSend}
                  disabled={!canSend}
                  aria-label={t("chat.sendMessage")}
                  className={cn(
                    "flex size-8 items-center justify-center rounded-full [@media(pointer:coarse)]:size-11",
                    canSend
                      ? "bg-primary text-primary-foreground hover:bg-primary/88 cursor-pointer"
                      : "bg-muted text-muted-foreground/35 cursor-not-allowed",
                  )}
                >
                  <IconArrowUp className="size-4 stroke-[2.5]" />
                </button>
              )}
            </div>
          </div>
        </div>

        <p className="text-muted-foreground pt-2 text-center text-xs select-none">
          {t("chat.composerDisclaimer")}
        </p>
      </div>
    </div>
  )
}
