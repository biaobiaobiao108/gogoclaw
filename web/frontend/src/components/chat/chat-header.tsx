import { IconLayoutSidebar, IconLoader2, IconSearch } from "@tabler/icons-react"
import { useTranslation } from "react-i18next"

import type { ModelInfo } from "@/api/models"
import { ModelSelector } from "@/components/chat/model-selector"
import { Button } from "@/components/ui/button"

interface ChatHeaderProps {
  isHistorySheet: boolean
  historyOpen: boolean
  chatRailCollapsed: boolean
  pendingSessionId: string | null | undefined
  onToggleHistory: () => void
  projectName: string | undefined
  sessionTitle: string | undefined
  onOpenCommandPalette: () => void
  hasAvailableModels: boolean
  defaultModelName: string
  apiKeyModels: ModelInfo[]
  localModels: ModelInfo[]
  settingDefault: boolean
  onModelChange: (modelName: string) => void
}

export function ChatHeader({
  isHistorySheet,
  historyOpen,
  chatRailCollapsed,
  pendingSessionId,
  onToggleHistory,
  projectName,
  sessionTitle,
  onOpenCommandPalette,
  hasAvailableModels,
  defaultModelName,
  apiKeyModels,
  localModels,
  settingDefault,
  onModelChange,
}: ChatHeaderProps) {
  const { t } = useTranslation()

  return (
    <header className="flex h-14 shrink-0 items-center gap-2 px-3 md:px-5">
      <Button
        variant="ghost"
        size="icon"
        className="text-muted-foreground"
        aria-label={t("chat.history")}
        aria-expanded={isHistorySheet ? historyOpen : !chatRailCollapsed}
        onClick={onToggleHistory}
      >
        {isHistorySheet && pendingSessionId ? (
          <IconLoader2 className="size-4 animate-spin motion-reduce:animate-none" />
        ) : (
          <IconLayoutSidebar className="size-4" />
        )}
      </Button>
      <div className="flex min-w-0 flex-1 items-center gap-2 pl-1">
        {projectName && (
          <>
            <span className="text-muted-foreground hidden max-w-[35%] truncate text-xs sm:inline">
              {projectName}
            </span>
            <span
              className="text-muted-foreground hidden text-xs sm:inline"
              aria-hidden="true"
            >
              /
            </span>
          </>
        )}
        <span className="text-foreground min-w-0 truncate text-sm font-medium">
          {sessionTitle || t("chat.newChat")}
        </span>
      </div>
      <Button
        variant="ghost"
        size="icon"
        className="text-muted-foreground shrink-0 md:hidden"
        onClick={onOpenCommandPalette}
        aria-label={t("commandPalette.open")}
        title={t("commandPalette.open")}
      >
        <IconSearch className="size-4" aria-hidden="true" />
      </Button>
      <div className="shrink-0">
        {hasAvailableModels && (
          <ModelSelector
            defaultModelName={defaultModelName}
            apiKeyModels={apiKeyModels}
            localModels={localModels}
            disabled={settingDefault}
            onValueChange={onModelChange}
          />
        )}
      </div>
    </header>
  )
}
