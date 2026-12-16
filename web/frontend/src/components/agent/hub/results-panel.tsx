import { IconLoader2, IconSearch, IconTools } from "@tabler/icons-react"
import { Link } from "@tanstack/react-router"
import { useTranslation } from "react-i18next"

import {
  type SkillRegistrySearchResult,
  type SkillSupportItem,
} from "@/api/skills"
import { Button } from "@/components/ui/button"
import { EmptyState, ErrorState, ListSkeleton } from "@/components/ui/states"

import { MarketSkillCard } from "./market-skill-card"

export function ResultsPanel({
  canSearchMarketplace,
  hasSubmittedQuery,
  submittedQuery,
  marketResults,
  marketSearchError,
  isMarketSearchInitialLoading,
  isMarketSearchLoadingMore,
  hasMoreMarketResults,
  canInstallFromMarketplace,
  getInstalledSkill,
  isInstallPending,
  onInstall,
  onViewInstalled,
  onLoadMore,
  onRetry,
}: {
  canSearchMarketplace: boolean
  hasSubmittedQuery: boolean
  submittedQuery: string
  marketResults: SkillRegistrySearchResult[]
  marketSearchError: unknown
  isMarketSearchInitialLoading: boolean
  isMarketSearchLoadingMore: boolean
  hasMoreMarketResults: boolean
  canInstallFromMarketplace: boolean
  getInstalledSkill: (installedName?: string) => SkillSupportItem | null
  isInstallPending: (result: SkillRegistrySearchResult) => boolean
  onInstall: (result: SkillRegistrySearchResult) => void
  onViewInstalled: () => void
  onLoadMore: () => void
  onRetry: () => void
}) {
  const { t } = useTranslation()

  if (!canSearchMarketplace) {
    return (
      <EmptyState
        icon={<IconTools className="size-5" aria-hidden="true" />}
        title={t("pages.agent.skills.marketplace_unavailable_title")}
        description={t("pages.agent.skills.marketplace_unavailable")}
        action={
          <Button variant="outline" size="sm" asChild>
            <Link to="/agent/tools">
              {t("pages.agent.skills.marketplace_open_tools")}
            </Link>
          </Button>
        }
      />
    )
  }

  if (!hasSubmittedQuery) {
    return (
      <EmptyState
        icon={<IconSearch className="size-5" aria-hidden="true" />}
        title={t("pages.agent.skills.marketplace_idle")}
      />
    )
  }

  return (
    <div className="space-y-4">
      <div className="border-warning/30 bg-warning/10 rounded-md border px-3 py-2 text-xs leading-5">
        <span className="font-medium">
          {t("pages.agent.skills.marketplace_notice_title")}:{" "}
        </span>
        <span className="text-muted-foreground">
          {t("pages.agent.skills.marketplace_notice_body")}
        </span>
      </div>

      {isMarketSearchInitialLoading ? (
        <div role="status" aria-live="polite">
          <span className="sr-only">
            {t("pages.agent.skills.marketplace_loading_results")}
          </span>
          <ListSkeleton rows={4} />
        </div>
      ) : marketSearchError ? (
        <ErrorState
          title={t("pages.agent.skills.marketplace_search_error")}
          description={
            marketSearchError instanceof Error
              ? marketSearchError.message
              : undefined
          }
          onRetry={onRetry}
          retryLabel={t("pages.agent.skills.marketplace_retry")}
        />
      ) : marketResults.length === 0 ? (
        <EmptyState
          icon={<IconSearch className="size-5" aria-hidden="true" />}
          title={t("pages.agent.skills.marketplace_empty_title")}
          description={t("pages.agent.skills.marketplace_empty_results", {
            query: submittedQuery,
          })}
        />
      ) : (
        <div className="space-y-3">
          <div className="border-border/60 flex flex-wrap items-baseline justify-between gap-2 border-b pb-2">
            <h3 className="text-sm font-medium">
              {t("pages.agent.skills.marketplace_results_title", {
                query: submittedQuery,
                count: marketResults.length,
              })}
            </h3>
            <span className="text-muted-foreground text-xs">
              {t("pages.agent.skills.marketplace_results_hint")}
            </span>
          </div>

          <div className="border-border/60 divide-border/60 divide-y border-b">
            {marketResults.map((result) => (
              <MarketSkillCard
                key={`${result.registry_name}:${result.slug}`}
                result={result}
                canInstall={canInstallFromMarketplace}
                installPending={isInstallPending(result)}
                installedSkill={getInstalledSkill(result.installed_name)}
                onInstall={() => onInstall(result)}
                onViewInstalled={onViewInstalled}
              />
            ))}
          </div>

          {hasMoreMarketResults && (
            <div className="flex justify-center pt-1">
              <Button
                variant="outline"
                size="sm"
                onClick={onLoadMore}
                disabled={isMarketSearchLoadingMore}
              >
                {isMarketSearchLoadingMore && (
                  <IconLoader2
                    className="size-4 animate-spin"
                    aria-hidden="true"
                  />
                )}
                {isMarketSearchLoadingMore
                  ? t("pages.agent.skills.marketplace_loading_more")
                  : t("pages.agent.skills.marketplace_load_more")}
              </Button>
            </div>
          )}
        </div>
      )}
    </div>
  )
}
