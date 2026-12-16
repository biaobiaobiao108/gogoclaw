import { useNavigate, useSearch } from "@tanstack/react-router"
import { useLayoutEffect, useRef } from "react"
import { useTranslation } from "react-i18next"

import { PageHeader } from "@/components/page-header"

import { ToolLibraryTab } from "./tool-library-tab"
import { ToolsTabs } from "./tools-tabs"
import type { ToolsPageTab } from "./types"
import { useToolsPage } from "./use-tools-page"
import { WebSearchTab } from "./web-search-tab"

export function ToolsPage() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const search = useSearch({ from: "/agent/tools" })
  const activeTab: ToolsPageTab =
    search.tab === "web-search" ? "web-search" : "library"
  const scrollContainerRef = useRef<HTMLDivElement | null>(null)
  const {
    expandedProvider,
    groupedTools,
    pendingToolName,
    providerLabelMap,
    searchQuery,
    statusFilter,
    tools,
    totalFilteredCount,
    webSearchDraft,
    hasToolsError,
    hasWebSearchError,
    isToolsLoading,
    isWebSearchLoading,
    isWebSearchSaving,
    isWebSearchDirty,
    setSearchQuery,
    setStatusFilter,
    saveWebSearchConfig,
    toggleExpandedProvider,
    toggleTool,
    updateWebSearchDraft,
    retryTools,
  } = useToolsPage()

  useLayoutEffect(() => {
    scrollContainerRef.current?.scrollTo({ top: 0 })
  }, [activeTab])

  const setActiveTab = (tab: ToolsPageTab) => {
    void navigate({
      to: "/agent/tools",
      search: tab === "web-search" ? { tab: "web-search" } : {},
      replace: true,
    })
  }

  return (
    <div className="bg-background flex h-full flex-col">
      <PageHeader title={t("navigation.tools", "Tools")} />
      <ToolsTabs activeTab={activeTab} onChange={setActiveTab} />

      <div
        ref={scrollContainerRef}
        className="min-h-0 flex-1 overflow-auto px-4 py-6 pb-20 sm:px-6"
      >
        <div className="mx-auto w-full max-w-5xl">
          {activeTab === "library" ? (
            <ToolLibraryTab
              allTools={tools}
              groupedTools={groupedTools}
              totalFilteredCount={totalFilteredCount}
              searchQuery={searchQuery}
              statusFilter={statusFilter}
              isLoading={isToolsLoading}
              hasError={hasToolsError}
              pendingToolName={pendingToolName}
              onSearchQueryChange={setSearchQuery}
              onStatusFilterChange={setStatusFilter}
              onOpenWebSearchSettings={() => setActiveTab("web-search")}
              onRetry={retryTools}
              onToggleTool={toggleTool}
            />
          ) : (
            <WebSearchTab
              draft={webSearchDraft}
              providerLabelMap={providerLabelMap}
              expandedProvider={expandedProvider}
              isLoading={isWebSearchLoading}
              hasError={hasWebSearchError}
              isSaving={isWebSearchSaving}
              isDirty={isWebSearchDirty}
              onSave={saveWebSearchConfig}
              onToggleProviderExpand={toggleExpandedProvider}
              onUpdateDraft={updateWebSearchDraft}
            />
          )}
        </div>
      </div>
    </div>
  )
}
