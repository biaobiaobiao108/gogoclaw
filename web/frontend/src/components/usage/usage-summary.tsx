import { useTranslation } from "react-i18next"

import type { UsageResponse } from "@/api/usage"

import { formatCost, formatNumber } from "./usage-format"

export function UsageSummary({ data }: { data: UsageResponse }) {
  const { t } = useTranslation()

  return (
    <section aria-label={t("usage.summary")}>
      <h2 className="text-muted-foreground mb-2 text-xs font-medium">
        {t("usage.periodLabel")}
      </h2>
      <div className="border-border/70 divide-border/60 grid divide-y border-y min-[390px]:grid-cols-3 min-[390px]:divide-x min-[390px]:divide-y-0">
        <Metric
          label={t("usage.calls")}
          value={formatNumber(data.totals.calls)}
        />
        <Metric
          label={t("usage.totalTokens")}
          value={formatNumber(data.totals.total_tokens)}
        />
        <Metric
          label={t("usage.estimatedCost")}
          value={formatCost(data.totals.cost_usd)}
        />
      </div>
      <div className="text-muted-foreground mt-3 flex flex-wrap items-baseline gap-x-4 gap-y-1 text-xs">
        <span className="text-foreground font-medium">
          {t("usage.todayLabel")}
        </span>
        <span>
          {t("usage.calls")} {formatNumber(data.today.calls)}
        </span>
        <span>
          {t("usage.tokens")} {formatNumber(data.today.total_tokens)}
        </span>
        <span>
          {t("usage.cost")} {formatCost(data.today.cost_usd)}
        </span>
      </div>
      {data.governance.daily_token_budget ? (
        <p className="text-muted-foreground mt-3 text-xs">
          {t("usage.budgetStatus", {
            used: formatNumber(data.today.total_tokens),
            limit: formatNumber(data.governance.daily_token_budget),
            mode:
              data.governance.on_budget_exceeded === "warn"
                ? t("pages.config.budget_exceeded_warn")
                : t("pages.config.budget_exceeded_stop"),
          })}
        </p>
      ) : null}
    </section>
  )
}

function Metric({ label, value }: { label: string; value: string }) {
  return (
    <div className="min-w-0 py-4 min-[390px]:px-3 min-[390px]:first:pl-0 min-[390px]:last:pr-0">
      <div className="text-muted-foreground text-xs">{label}</div>
      <div className="mt-1.5 truncate text-2xl font-medium tracking-tight">
        {value}
      </div>
    </div>
  )
}
