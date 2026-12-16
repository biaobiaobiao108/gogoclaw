import { Link } from "@tanstack/react-router"
import { useAtomValue } from "jotai"
import { useCallback, useEffect, useMemo, useRef, useState } from "react"
import { useTranslation } from "react-i18next"

import { ChatComposer } from "@/components/chat/chat-composer"
import { ChatHeader } from "@/components/chat/chat-header"
import {
  ChatScrollToBottom,
  ChatTurnControls,
} from "@/components/chat/chat-page-notices"
import { ChatStreamRowContent } from "@/components/chat/chat-stream-row"
import { SessionHistoryMenu } from "@/components/chat/session-history-menu"
import { Button } from "@/components/ui/button"
import { useWorkspaceShell } from "@/components/workspace-shell"
import {
  retryChatMessage,
  saveMessageFeedback,
  selectChatBranch,
} from "@/features/chat/controller"
import { CHAT_ATTACHMENT_ACCEPT } from "@/features/chat/image-input"
import { useChatAttachments } from "@/features/chat/use-chat-attachments"
import { useChatDraft } from "@/features/chat/use-chat-draft"
import { useChatStreamViewport } from "@/features/chat/use-chat-stream-viewport"
import { saveSessionViewport } from "@/features/chat/viewport"
import { useChatModels } from "@/hooks/use-chat-models"
import { useGateway } from "@/hooks/use-gateway"
import { useIsHistorySheet } from "@/hooks/use-mobile"
import { usePicoChat } from "@/hooks/use-pico-chat"
import { isFirstUse, setFirstUse } from "@/lib/first-use"
import {
  activeSessionProjectNameAtom,
  activeSessionTitleAtom,
} from "@/store/chat"
import type { ChatMessage } from "@/store/chat"

import {
  buildChatStreamRows,
  type ChatStreamRow,
  resolveChatInputDisabledReason,
} from "./chat-page-logic"

export function ChatPage() {
  const { t } = useTranslation()
  const chatColumnRef = useRef<HTMLDivElement>(null)
  const chatDockRef = useRef<HTMLDivElement>(null)
  const isHistorySheet = useIsHistorySheet()
  const { chatRailCollapsed, toggleChatRail, openCommandPalette } =
    useWorkspaceShell()
  const activeSessionTitle = useAtomValue(activeSessionTitleAtom)
  const activeSessionProjectName = useAtomValue(activeSessionProjectNameAtom)

  useEffect(() => {
    const column = chatColumnRef.current
    const dock = chatDockRef.current
    if (!column || !dock) return

    const updateDockHeight = () => {
      column.style.setProperty(
        "--chat-dock-height",
        `${Math.ceil(dock.getBoundingClientRect().height)}px`,
      )
    }
    const observer = new ResizeObserver(updateDockHeight)
    observer.observe(dock)
    updateDockHeight()

    return () => {
      observer.disconnect()
      column.style.removeProperty("--chat-dock-height")
    }
  }, [])

  const {
    messages,
    connectionState,
    isTyping,
    activeTurn,
    recentActivities,
    recentPlan,
    turnHistory,
    historyTurn,
    pendingApproval,
    interrupted,
    activeSessionId,
    pendingSessionId,
    contextUsage,
    branches,
    isBranchSwitching,
    sendMessage,
    respondToApproval,
    switchSession,
    newChat,
    isHistoryLoading,
    historyError,
    isLoadingOlderHistory,
    hasOlderHistory,
    loadOlderHistory,
    retryHistory,
  } = usePicoChat()

  const {
    input,
    attachments,
    thinkingLevel,
    editingMessageId,
    setInput,
    setAttachments,
    setThinkingLevel,
    setEditingMessageId,
  } = useChatDraft(activeSessionId)
  const [firstUse, setFirstUseVisible] = useState(isFirstUse)
  const firstReplyReady =
    firstUse &&
    !activeTurn &&
    !isTyping &&
    !interrupted &&
    historyTurn?.status === "completed" &&
    messages.some(
      (message) =>
        message.role === "assistant" &&
        message.turnId === (historyTurn.replyTurnId ?? historyTurn.turnId) &&
        (!message.kind || message.kind === "normal") &&
        Boolean(message.content.trim()),
    )
  const dismissFirstUse = () => {
    setFirstUse(false)
    setFirstUseVisible(false)
  }

  const [historyOpen, setHistoryOpen] = useState(false)
  const composerTextareaRef = useRef<HTMLTextAreaElement>(null)

  const messageActionsDisabled = Boolean(
    activeTurn || isTyping || isBranchSwitching,
  )

  useEffect(() => {
    if (!isHistorySheet) setHistoryOpen(false)
  }, [isHistorySheet])

  const { state: gwState } = useGateway()
  const isGatewayRunning = gwState === "running"

  const {
    defaultModelName,
    hasAvailableModels,
    apiKeyModels,
    localModels,
    settingDefault,
    handleSetDefault,
    modelsLoading,
    modelsError,
    reloadModels,
  } = useChatModels({ isConnected: isGatewayRunning })
  const hasDefaultModel = Boolean(defaultModelName)
  const inputDisabledReason = resolveChatInputDisabledReason({
    hasDefaultModel,
    connectionState,
    gatewayState: gwState,
  })
  const composerDisabledReason =
    !hasDefaultModel && modelsLoading
      ? "modelsLoading"
      : !hasDefaultModel && modelsError
        ? "modelsError"
        : inputDisabledReason
  const canInput = composerDisabledReason === null

  const {
    fileInputRef,
    isDragActive,
    discardAttachments,
    handleAddAttachments,
    handleRemoveAttachment,
    handleRetryAttachment,
    handleImageSelection,
    handleComposerPaste,
    handleComposerDragEnter,
    handleComposerDragLeave,
    handleComposerDragOver,
    handleComposerDrop,
  } = useChatAttachments({
    activeSessionId,
    attachments,
    setAttachments,
    canInput,
    t,
  })

  const handleNewChat = useCallback(() => {
    void newChat()
    requestAnimationFrame(() => {
      composerTextareaRef.current?.focus()
    })
  }, [newChat])

  const handleNewChatInProject = useCallback(
    (projectId: string) => {
      void newChat(projectId)
      setHistoryOpen(false)
      requestAnimationFrame(() => {
        composerTextareaRef.current?.focus()
      })
    },
    [newChat],
  )

  const handleSend = () => {
    const readyAttachments = attachments.filter(
      (attachment) =>
        attachment.status === undefined || attachment.status === "ready",
    )
    if (
      (!input.trim() && readyAttachments.length === 0) ||
      !canInput ||
      attachments.some(
        (attachment) =>
          attachment.status === "uploading" || attachment.status === "failed",
      )
    )
      return
    if (
      sendMessage({
        content: input,
        attachments: readyAttachments,
        thinkingLevel,
        ...(editingMessageId
          ? { action: "edit" as const, targetMessageId: editingMessageId }
          : {}),
      })
    ) {
      setInput("")
      setAttachments([])
      setEditingMessageId(null)
      // Always auto-scroll on new user message send
      autoScrollEnabledRef.current = true
      requestAnimationFrame(() => {
        scrollToBottom("smooth")
      })
    }
  }

  const handleEditMessage = (message: ChatMessage) => {
    if (
      message.role !== "user" ||
      message.deliveryStatus === "sending" ||
      messageActionsDisabled
    )
      return
    setEditingMessageId(message.id)
    setInput(message.content)
    setAttachments(
      (message.attachments ?? []).map((attachment) => ({
        ...attachment,
        status: attachment.url ? ("ready" as const) : ("failed" as const),
      })),
    )
  }

  const handleRegenerateMessage = (messageId: string) => {
    if (!canInput || messageActionsDisabled) return
    sendMessage({
      content: "",
      action: "regenerate",
      targetMessageId: messageId,
      thinkingLevel,
    })
  }

  const branchByVersion = useMemo(() => {
    const map = new Map<string, NonNullable<typeof branches>[number]>()
    for (const group of branches ?? []) {
      for (const version of group.versions) map.set(version.id, group)
    }
    return map
  }, [branches])

  const cancelEditingMessage = () => {
    discardAttachments(attachments)
    setEditingMessageId(null)
    setInput("")
    setAttachments([])
  }

  const canSubmit =
    canInput &&
    !attachments.some(
      (attachment) =>
        attachment.status === "uploading" || attachment.status === "failed",
    ) &&
    (Boolean(input.trim()) || attachments.length > 0)

  const streamRows = useMemo<ChatStreamRow[]>(() => {
    return buildChatStreamRows({
      messages,
      turnHistory,
      activeTurn,
      recentActivities,
      recentPlan,
      isTyping,
      hasOlderHistory,
      isHistoryLoading,
      historyError,
    })
  }, [
    activeTurn,
    hasOlderHistory,
    historyError,
    isHistoryLoading,
    isTyping,
    messages,
    recentActivities,
    recentPlan,
    turnHistory,
  ])

  const {
    scrollRef,
    streamContentRef,
    autoScrollEnabledRef,
    expandedProcesses,
    setExpandedProcesses,
    isAtBottom,
    scrollToBottom,
    handleScroll,
    handleLoadOlderHistory,
    streamVirtualizer,
    handleMeasureElement,
  } = useChatStreamViewport({
    activeSessionId,
    streamRows,
    loadOlderHistory,
  })

  const streamingMessageId = (() => {
    if (!activeTurn && !isTyping) {
      return undefined
    }
    for (let i = messages.length - 1; i >= 0; i -= 1) {
      if (messages[i].role === "assistant") {
        return messages[i].id
      }
    }
    return undefined
  })()

  return (
    <div className="chat-surface flex h-full min-w-0 flex-col">
      <div className="flex min-h-0 flex-1 overflow-hidden">
        <SessionHistoryMenu
          activeSessionId={activeSessionId}
          open={historyOpen}
          onOpenChange={setHistoryOpen}
          onSwitchSession={switchSession}
          onDeletedActiveSession={handleNewChat}
          onNewChatInProject={handleNewChatInProject}
          onNewChat={handleNewChat}
        />
        <div
          ref={chatColumnRef}
          className="relative flex min-w-0 flex-1 flex-col"
        >
          <ChatHeader
            isHistorySheet={isHistorySheet}
            historyOpen={historyOpen}
            chatRailCollapsed={chatRailCollapsed}
            pendingSessionId={pendingSessionId}
            onToggleHistory={() => {
              if (isHistorySheet) setHistoryOpen(true)
              else toggleChatRail()
            }}
            projectName={activeSessionProjectName}
            sessionTitle={activeSessionTitle}
            onOpenCommandPalette={openCommandPalette}
            hasAvailableModels={hasAvailableModels}
            defaultModelName={defaultModelName}
            apiKeyModels={apiKeyModels}
            localModels={localModels}
            settingDefault={settingDefault}
            onModelChange={handleSetDefault}
          />
          {firstReplyReady && (
            <div className="border-border flex shrink-0 flex-wrap items-center gap-2 border-b px-4 py-2 text-xs">
              <span className="mr-auto">{t("firstUse.replyReady")}</span>
              <Button asChild size="sm" variant="outline">
                <Link to="/channels" onClick={dismissFirstUse}>
                  {t("firstUse.connectChannel")}
                </Link>
              </Button>
              <Button size="sm" variant="ghost" onClick={dismissFirstUse}>
                {t("firstUse.done")}
              </Button>
            </div>
          )}
          {modelsError && (
            <div
              role="alert"
              className="mx-4 flex shrink-0 items-center justify-between gap-3 py-2 text-sm"
            >
              <span>{t("chat.modelsLoadFailed")}</span>
              <Button
                variant="outline"
                size="sm"
                disabled={modelsLoading}
                onClick={() => void reloadModels()}
              >
                {t("chat.historyRetry")}
              </Button>
            </div>
          )}

          <div
            ref={scrollRef}
            onScroll={handleScroll}
            onPointerDown={(event) => {
              if (
                event.clientX >=
                event.currentTarget.getBoundingClientRect().left +
                  event.currentTarget.clientWidth
              )
                autoScrollEnabledRef.current = false
            }}
            onWheel={(event) => {
              if (event.deltaY < 0) autoScrollEnabledRef.current = false
            }}
            onTouchMove={() => {
              autoScrollEnabledRef.current = false
            }}
            onKeyDown={(event) => {
              if (["ArrowUp", "PageUp", "Home"].includes(event.key))
                autoScrollEnabledRef.current = false
            }}
            className="min-h-0 flex-1 overflow-y-auto px-4 py-6 md:px-8"
            style={{
              paddingBottom: "calc(var(--chat-dock-height, 144px) + 12px)",
              // Keep the centered reading column aligned with the composer
              // outside the scrollbar's width.
              scrollbarGutter: "stable both-edges",
            }}
          >
            <div
              ref={streamContentRef}
              className="relative mx-auto w-full max-w-3xl"
              style={{ height: `${streamVirtualizer.getTotalSize()}px` }}
              role="list"
              aria-label={t("chat.conversation")}
            >
              {streamVirtualizer.getVirtualItems().map((virtualRow) => {
                const row = streamRows[virtualRow.index]
                if (!row) return null
                return (
                  <div
                    key={virtualRow.key}
                    ref={handleMeasureElement}
                    data-index={virtualRow.index}
                    role="listitem"
                    className="absolute top-0 left-0 w-full pb-6"
                    style={{ transform: `translateY(${virtualRow.start}px)` }}
                  >
                    <ChatStreamRowContent
                      row={row}
                      isLoadingOlderHistory={isLoadingOlderHistory}
                      onLoadOlder={() => void handleLoadOlderHistory()}
                      onRetryHistory={() => void retryHistory()}
                      modelsLoading={modelsLoading}
                      modelsError={modelsError}
                      hasDefaultModel={hasDefaultModel}
                      hasAvailableModels={hasAvailableModels}
                      defaultModelName={defaultModelName}
                      inputDisabledReason={inputDisabledReason}
                      onSelectPrompt={(prompt) => setInput(prompt)}
                      branchGroup={
                        row.kind === "reply" && row.lastText
                          ? branchByVersion.get(row.lastText.id)
                          : undefined
                      }
                      onFeedback={(messageId, value) =>
                        void saveMessageFeedback(messageId, value)
                      }
                      onRegenerate={handleRegenerateMessage}
                      onSelectBranch={selectChatBranch}
                      messageActionsDisabled={messageActionsDisabled}
                      isBranchSwitching={isBranchSwitching}
                      streamingMessageId={streamingMessageId}
                      onEditMessage={handleEditMessage}
                      connectionState={connectionState}
                      onRetryMessage={retryChatMessage}
                      activeTurn={activeTurn}
                      recentActivities={recentActivities}
                      waitingForApproval={Boolean(pendingApproval)}
                      expandedProcesses={expandedProcesses}
                      onToggleProcess={(messageId) =>
                        setExpandedProcesses((previous) => {
                          const next = {
                            ...previous,
                            [messageId]: !(previous[messageId] ?? false),
                          }
                          saveSessionViewport(activeSessionId, {
                            expandedProcesses: next,
                          })
                          return next
                        })
                      }
                    />{" "}
                  </div>
                )
              })}
            </div>
          </div>

          {!isAtBottom && (
            <ChatScrollToBottom onClick={() => scrollToBottom("smooth")} />
          )}
          <input
            ref={fileInputRef}
            type="file"
            accept={CHAT_ATTACHMENT_ACCEPT || undefined}
            multiple
            className="hidden"
            onChange={handleImageSelection}
          />

          <div
            ref={chatDockRef}
            className="pointer-events-none absolute inset-x-0 bottom-0 z-20 flex flex-col"
          >
            <div className="pointer-events-auto">
              <ChatTurnControls
                plan={activeTurn?.plan}
                approval={pendingApproval}
                interrupted={Boolean(
                  interrupted && !activeTurn && !isTyping && canInput,
                )}
                historyTurn={historyTurn}
                onContinue={() =>
                  sendMessage({ content: "", taskAction: "resume_answer" })
                }
                onRespond={respondToApproval}
              />
            </div>
            <ChatComposer
              textareaRef={composerTextareaRef}
              input={input}
              attachments={attachments}
              onInputChange={setInput}
              onAddAttachments={handleAddAttachments}
              onPaste={handleComposerPaste}
              onDragEnter={handleComposerDragEnter}
              onDragLeave={handleComposerDragLeave}
              onDragOver={handleComposerDragOver}
              onDrop={handleComposerDrop}
              onRemoveAttachment={handleRemoveAttachment}
              onRetryAttachment={handleRetryAttachment}
              onSend={handleSend}
              onStop={() => sendMessage({ content: "", taskAction: "stop" })}
              isRunning={Boolean(activeTurn) || isTyping}
              onContextDetail={() => {
                sendMessage({ content: "/context", attachments: [] })
              }}
              inputDisabledReason={composerDisabledReason}
              canSend={canSubmit}
              isDragActive={isDragActive}
              contextUsage={contextUsage}
              thinkingLevel={thinkingLevel}
              onThinkingLevelChange={setThinkingLevel}
              editing={editingMessageId !== null}
              onCancelEdit={cancelEditingMessage}
            />
          </div>
        </div>
      </div>
    </div>
  )
}
