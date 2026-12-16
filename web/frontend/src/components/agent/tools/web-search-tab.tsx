import { useTranslation } from "react-i18next"

import type { WebSearchConfigResponse } from "@/api/tools"
import { ConfigChangeNotice } from "@/components/config-change-notice"
import { Button } from "@/components/ui/button"
import { Skeleton } from "@/components/ui/skeleton"

import type { WebSearchDraftUpdater } from "./types"
import { WebSearchGeneralSettings } from "./web-search-general-settings"
import { WebSearchProviderSettings } from "./web-search-provider-settings"

interface WebSearchTabProps {
  draft: WebSearchConfigResponse | null
  providerLabelMap: Map<string, string>
  expandedProvider: string | null
  isLoading: boolean
  hasError: boolean
  isSaving: boolean
  isDirty: boolean
  onSave: () => void
  onToggleProviderExpand: (providerId: string) => void
  onUpdateDraft: WebSearchDraftUpdater
}

export function WebSearchTab({
  draft,
  providerLabelMap,
  expandedProvider,
  isLoading,
  hasError,
  isSaving,
  isDirty,
  onSave,
  onToggleProviderExpand,
  onUpdateDraft,
}: WebSearchTabProps) {
  const { t } = useTranslation()

  return (
    <div className="space-y-8 pt-1">
      {hasError ? (
        <div className="py-20 text-center">
          <p className="text-destructive font-medium">
            {t(
              "pages.agent.tools.web_search.load_error",
              "Failed to load web search configuration",
            )}
          </p>
        </div>
      ) : isLoading || !draft ? (
        <LoadingState />
      ) : (
        <>
          <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
            <p className="text-muted-foreground max-w-2xl text-sm leading-5">
              {t(
                "pages.agent.tools.web_search.description",
                "Configure how the web search tool behaves by default, including whether the model may use its built-in search capability.",
              )}
            </p>
            <Button size="sm" onClick={onSave} disabled={!isDirty || isSaving}>
              {t("pages.agent.tools.web_search.save", "Save Changes")}
            </Button>
          </div>

          {isDirty && (
            <ConfigChangeNotice
              kind="save"
              title={t("common.saveChangesTitle")}
              description={t("pages.agent.tools.web_search.unsaved_prompt")}
            />
          )}

          <div className="space-y-8">
            <WebSearchGeneralSettings
              draft={draft}
              onUpdateDraft={onUpdateDraft}
            />
            <WebSearchProviderSettings
              providerLabelMap={providerLabelMap}
              settings={draft.settings}
              expandedProvider={expandedProvider}
              onToggleProviderExpand={onToggleProviderExpand}
              onUpdateDraft={onUpdateDraft}
            />
          </div>
        </>
      )}
    </div>
  )
}

function LoadingState() {
  return (
    <div className="space-y-8">
      <Skeleton className="h-24 rounded-lg" />
      <Skeleton className="h-64 rounded-lg" />
    </div>
  )
}
