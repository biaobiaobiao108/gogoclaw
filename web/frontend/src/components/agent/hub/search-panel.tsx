import { IconAlertTriangle, IconLoader2, IconSearch } from "@tabler/icons-react"
import { Link } from "@tanstack/react-router"
import { useTranslation } from "react-i18next"

import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"

import type { UnavailableToolMessage } from "./tool-support"

export function SearchPanel({
  marketQuery,
  canSearchMarketplace,
  isMarketSearchInitialLoading,
  unavailableToolMessages,
  onMarketQueryChange,
  onSearchSubmit,
}: {
  marketQuery: string
  canSearchMarketplace: boolean
  isMarketSearchInitialLoading: boolean
  unavailableToolMessages: UnavailableToolMessage[]
  onMarketQueryChange: (value: string) => void
  onSearchSubmit: () => void
}) {
  const { t } = useTranslation()

  return (
    <section className="space-y-4" aria-labelledby="hub-search-title">
      <div className="space-y-1">
        <h2 id="hub-search-title" className="text-sm font-semibold">
          {t("pages.agent.skills.marketplace_title")}
        </h2>
        <p className="text-muted-foreground max-w-2xl text-sm leading-5">
          {t("pages.agent.skills.marketplace_description")}
        </p>
      </div>

      <form
        className="flex w-full items-center gap-2"
        onSubmit={(event) => {
          event.preventDefault()
          onSearchSubmit()
        }}
      >
        <div className="relative min-w-0 flex-1">
          <IconSearch
            className="text-muted-foreground pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2"
            aria-hidden="true"
          />
          <Input
            id="hub-skill-search"
            value={marketQuery}
            onChange={(event) => onMarketQueryChange(event.target.value)}
            aria-label={t("pages.agent.skills.marketplace_search_placeholder")}
            placeholder={t("pages.agent.skills.marketplace_search_placeholder")}
            className="pl-9"
            disabled={!canSearchMarketplace}
          />
        </div>
        <Button
          type="submit"
          className="min-w-20 shrink-0"
          aria-label={t("pages.agent.skills.marketplace_search_action")}
          aria-busy={isMarketSearchInitialLoading}
          disabled={
            !canSearchMarketplace ||
            isMarketSearchInitialLoading ||
            marketQuery.trim() === ""
          }
        >
          {isMarketSearchInitialLoading && (
            <IconLoader2 className="size-4 animate-spin" aria-hidden="true" />
          )}
          <span>
            {isMarketSearchInitialLoading
              ? t("pages.agent.skills.marketplace_searching")
              : t("pages.agent.skills.marketplace_search_action")}
          </span>
        </Button>
      </form>

      {unavailableToolMessages.length > 0 && (
        <div
          role="status"
          className="border-warning/30 bg-warning/10 rounded-md border px-3 py-2.5 text-sm"
        >
          <div className="flex items-start gap-2">
            <IconAlertTriangle
              className="text-warning mt-0.5 size-4 shrink-0"
              aria-hidden="true"
            />
            <div className="min-w-0 flex-1 space-y-1">
              {unavailableToolMessages.map((item) => (
                <p key={item.key} className="leading-5">
                  <span className="font-medium">{item.label}: </span>
                  <span className="text-muted-foreground">{item.message}</span>
                </p>
              ))}
            </div>
            <Button variant="outline" size="sm" asChild>
              <Link to="/agent/tools">
                {t("pages.agent.skills.marketplace_open_tools")}
              </Link>
            </Button>
          </div>
        </div>
      )}
    </section>
  )
}
