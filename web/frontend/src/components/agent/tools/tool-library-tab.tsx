import {
  IconAlertTriangle,
  IconSearch,
  IconSettings,
} from "@tabler/icons-react"
import { useTranslation } from "react-i18next"

import type { ToolSupportItem } from "@/api/tools"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import { EmptyState, ErrorState, ListSkeleton } from "@/components/ui/states"
import { Switch } from "@/components/ui/switch"
import { cn } from "@/lib/utils"

import { ToolStatusBadge } from "./tool-status-badge"
import type { GroupedTools, ToolStatusFilter } from "./types"

interface ToolLibraryTabProps {
  allTools: ToolSupportItem[]
  groupedTools: GroupedTools
  totalFilteredCount: number
  searchQuery: string
  statusFilter: ToolStatusFilter
  isLoading: boolean
  hasError: boolean
  pendingToolName: string | null
  onSearchQueryChange: (value: string) => void
  onStatusFilterChange: (value: ToolStatusFilter) => void
  onOpenWebSearchSettings: () => void
  onRetry: () => void
  onToggleTool: (name: string, enabled: boolean) => void
}

export function ToolLibraryTab({
  allTools,
  groupedTools,
  totalFilteredCount,
  searchQuery,
  statusFilter,
  isLoading,
  hasError,
  pendingToolName,
  onSearchQueryChange,
  onStatusFilterChange,
  onOpenWebSearchSettings,
  onRetry,
  onToggleTool,
}: ToolLibraryTabProps) {
  const { t } = useTranslation()

  return (
    <div className="space-y-5">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center">
        <div className="relative min-w-0 flex-1 sm:max-w-80">
          <IconSearch
            className="text-muted-foreground pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2"
            aria-hidden="true"
          />
          <Input
            type="search"
            aria-label={t("pages.agent.tools.search_placeholder")}
            placeholder={t("pages.agent.tools.search_placeholder")}
            className="pl-9"
            value={searchQuery}
            onChange={(event) => onSearchQueryChange(event.target.value)}
          />
        </div>

        <Select
          value={statusFilter}
          onValueChange={(value) =>
            onStatusFilterChange(value as ToolStatusFilter)
          }
        >
          <SelectTrigger
            className="w-full sm:w-40"
            aria-label={t("pages.agent.tools.filter.all")}
          >
            <SelectValue placeholder={t("pages.agent.tools.filter.all")} />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="all">
              {t("pages.agent.tools.filter.all")}
            </SelectItem>
            <SelectItem value="enabled">
              {t("pages.agent.tools.filter.enabled")}
            </SelectItem>
            <SelectItem value="disabled">
              {t("pages.agent.tools.filter.disabled")}
            </SelectItem>
            <SelectItem value="blocked">
              {t("pages.agent.tools.filter.blocked")}
            </SelectItem>
          </SelectContent>
        </Select>
      </div>

      {hasError ? (
        <ErrorState
          title={t("pages.agent.load_error")}
          onRetry={onRetry}
          retryLabel={t("common.retry")}
        />
      ) : isLoading ? (
        <LibraryLoadingState />
      ) : totalFilteredCount === 0 ? (
        <EmptyState
          icon={<IconSearch className="size-5" aria-hidden="true" />}
          title={
            allTools.length === 0
              ? t("pages.agent.tools.empty")
              : t("pages.agent.tools.no_results")
          }
          description={
            allTools.length === 0
              ? undefined
              : t("pages.agent.tools.no_results_hint")
          }
        />
      ) : (
        <div className="space-y-5">
          {groupedTools.map(([category, items]) => (
            <section key={category} className="space-y-2">
              <div className="flex items-baseline gap-2">
                <h3 className="text-foreground text-sm font-semibold">
                  {t(`pages.agent.tools.categories.${category}`, category)}
                </h3>
                <span className="text-muted-foreground text-xs">
                  {items.length}
                </span>
              </div>
              <div className="border-border/60 divide-border/60 border-y">
                {items.map((tool) => (
                  <ToolRow
                    key={tool.name}
                    tool={tool}
                    isPending={pendingToolName === tool.name}
                    onOpenWebSearchSettings={onOpenWebSearchSettings}
                    onToggleTool={onToggleTool}
                  />
                ))}
              </div>
            </section>
          ))}
        </div>
      )}
    </div>
  )
}

function ToolRow({
  tool,
  isPending,
  onOpenWebSearchSettings,
  onToggleTool,
}: {
  tool: ToolSupportItem
  isPending: boolean
  onOpenWebSearchSettings: () => void
  onToggleTool: (name: string, enabled: boolean) => void
}) {
  const { t } = useTranslation()
  const reasonText = tool.reason_code
    ? t(
        `pages.agent.tools.reasons.${tool.reason_code}`,
        t("pages.agent.tools.reason_unknown"),
      )
    : ""
  const isEnabled = tool.status === "enabled"
  const canToggle = tool.status === "enabled" || tool.status === "disabled"
  const isWebSearchTool = tool.name === "web_search"
  const description = t(
    `pages.agent.tools.descriptions.${tool.name}`,
    tool.description,
  )
  const accessLabel =
    tool.status === "disabled"
      ? t("pages.agent.tools.access.disabled")
      : tool.status === "blocked" || tool.access === "blocked"
        ? t("pages.agent.tools.access.blocked")
        : tool.access === "approval"
          ? t("pages.agent.tools.access.approval")
          : tool.access === "allowed"
            ? t("pages.agent.tools.access.allowed")
            : ""

  return (
    <div
      className={cn(
        "flex flex-col gap-3 py-3 sm:flex-row sm:items-start sm:justify-between",
        tool.status === "disabled" && "opacity-80",
      )}
    >
      <div className="min-w-0 flex-1">
        <div className="flex min-w-0 flex-wrap items-center gap-2">
          <h4 className="text-foreground min-w-0 font-mono text-sm font-medium break-all">
            {tool.name}
          </h4>
          <ToolStatusBadge status={tool.status} />
        </div>
        <p className="text-muted-foreground mt-1 text-sm leading-5">
          {description}
        </p>
        {(accessLabel || reasonText) && (
          <div className="text-muted-foreground mt-1.5 flex flex-wrap items-center gap-x-3 gap-y-1 text-xs">
            {accessLabel && <span>{accessLabel}</span>}
            {reasonText && (
              <span className="text-warning inline-flex items-center gap-1">
                <IconAlertTriangle
                  className="size-3.5 shrink-0"
                  aria-hidden="true"
                />
                {reasonText}
              </span>
            )}
          </div>
        )}
      </div>

      <div className="flex shrink-0 items-center gap-2 self-end sm:self-start">
        {isWebSearchTool && (
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={onOpenWebSearchSettings}
          >
            <IconSettings className="size-4" aria-hidden="true" />
            {t("pages.agent.tools.web_search.configure")}
          </Button>
        )}
        <Switch
          checked={isEnabled}
          disabled={isPending || !canToggle}
          onCheckedChange={(checked) =>
            canToggle && onToggleTool(tool.name, checked)
          }
          aria-label={t("pages.agent.tools.toggle_tool", {
            name: tool.name,
          })}
        />
      </div>
    </div>
  )
}

function LibraryLoadingState() {
  return (
    <div className="space-y-5">
      {[1, 2].map((groupIndex) => (
        <div key={groupIndex} className="space-y-2">
          <div className="bg-muted/50 h-5 w-28 animate-pulse rounded-md motion-reduce:animate-none" />
          <ListSkeleton rows={3} />
        </div>
      ))}
    </div>
  )
}
