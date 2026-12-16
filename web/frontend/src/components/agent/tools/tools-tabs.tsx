import { useTranslation } from "react-i18next"

import { SegmentedControl } from "@/components/ui/segmented-control"

import type { ToolsPageTab } from "./types"

interface ToolsTabsProps {
  activeTab: ToolsPageTab
  onChange: (tab: ToolsPageTab) => void
}

const tabs: Array<{
  defaultLabel: string
  key: ToolsPageTab
  translationKey: string
}> = [
  {
    key: "library",
    translationKey: "pages.agent.tools.library_title",
    defaultLabel: "Tool Library",
  },
  {
    key: "web-search",
    translationKey: "pages.agent.tools.web_search.title",
    defaultLabel: "Web Search",
  },
]

export function ToolsTabs({ activeTab, onChange }: ToolsTabsProps) {
  const { t } = useTranslation()

  return (
    <div className="border-border/60 border-b px-4 py-2 sm:px-6">
      <SegmentedControl
        value={activeTab}
        onChange={onChange}
        ariaLabel={t("navigation.tools")}
        options={tabs.map((tab) => ({
          value: tab.key,
          label: t(tab.translationKey, tab.defaultLabel),
        }))}
      />
    </div>
  )
}
