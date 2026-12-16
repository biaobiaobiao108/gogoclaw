import { IconSearch } from "@tabler/icons-react"
import { useTranslation } from "react-i18next"

import { Input } from "@/components/ui/input"
import { SegmentedControl } from "@/components/ui/segmented-control"
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"

import { getOriginLabel } from "./origin-utils"
import type { SkillLayoutMode, SkillSortOption } from "./types"

interface FilterBarProps {
  searchQuery: string
  sourceFilter: string
  availableOrigins: string[]
  sortOrder: SkillSortOption
  layoutMode: SkillLayoutMode
  onSearchQueryChange: (value: string) => void
  onSourceFilterChange: (value: string) => void
  onSortOrderChange: (value: SkillSortOption) => void
  onLayoutModeChange: (value: SkillLayoutMode) => void
}

export function FilterBar({
  searchQuery,
  sourceFilter,
  availableOrigins,
  sortOrder,
  layoutMode,
  onSearchQueryChange,
  onSourceFilterChange,
  onSortOrderChange,
  onLayoutModeChange,
}: FilterBarProps) {
  const { t } = useTranslation()

  return (
    <div className="border-border/60 flex flex-wrap items-end gap-3 border-y py-3">
      <div className="relative min-w-48 flex-1">
        <IconSearch
          className="text-muted-foreground pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2"
          aria-hidden="true"
        />
        <Input
          type="search"
          value={searchQuery}
          onChange={(event) => onSearchQueryChange(event.target.value)}
          aria-label={t("pages.agent.skills.search_placeholder")}
          placeholder={t("pages.agent.skills.search_placeholder")}
          className="pl-9"
        />
      </div>

      <div className="w-[calc(50%-0.375rem)] space-y-1 sm:w-36">
        <span className="text-muted-foreground block text-xs">
          {t("pages.agent.skills.source_label")}
        </span>
        <Select value={sourceFilter} onValueChange={onSourceFilterChange}>
          <SelectTrigger
            className="w-full"
            aria-label={t("pages.agent.skills.source_label")}
          >
            <SelectValue />
          </SelectTrigger>
          <SelectContent align="end">
            <SelectItem value="all">
              {t("pages.agent.skills.origin.all")}
            </SelectItem>
            {availableOrigins.map((origin) => (
              <SelectItem key={origin} value={origin}>
                {getOriginLabel(origin, t)}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </div>

      <div className="w-[calc(50%-0.375rem)] space-y-1 sm:w-40">
        <span className="text-muted-foreground block text-xs">
          {t("pages.agent.skills.sort_label")}
        </span>
        <Select
          value={sortOrder}
          onValueChange={(value) => onSortOrderChange(value as SkillSortOption)}
        >
          <SelectTrigger
            className="w-full"
            aria-label={t("pages.agent.skills.sort_label")}
          >
            <SelectValue />
          </SelectTrigger>
          <SelectContent align="end">
            <SelectItem value="name-asc">
              {t("pages.agent.skills.sort.name_asc")}
            </SelectItem>
            <SelectItem value="name-desc">
              {t("pages.agent.skills.sort.name_desc")}
            </SelectItem>
            <SelectItem value="source">
              {t("pages.agent.skills.sort.source")}
            </SelectItem>
          </SelectContent>
        </Select>
      </div>

      <div className="space-y-1">
        <span className="text-muted-foreground block text-xs">
          {t("pages.agent.skills.layout_label")}
        </span>
        <SegmentedControl
          value={layoutMode}
          onChange={onLayoutModeChange}
          ariaLabel={t("pages.agent.skills.layout_label")}
          options={[
            {
              value: "grouped",
              label: t("pages.agent.skills.layout.grouped"),
            },
            { value: "grid", label: t("pages.agent.skills.layout.grid") },
          ]}
        />
      </div>
    </div>
  )
}
