import { useEffect, useState } from "react"
import { useTranslation } from "react-i18next"

import { getUsage, type UsageResponse } from "@/api/usage"
import { PageHeader } from "@/components/page-header"
import { SegmentedControl } from "@/components/ui/segmented-control"

import { UsageBreakdownTable } from "./usage-breakdown-table"
import { UsageDailyTrend } from "./usage-daily-trend"
import { hasUsageActivity } from "./usage-format"
import {
  UsageEmptyState,
  UsageErrorState,
  UsageLoadingState,
} from "./usage-states"
import { UsageSummary } from "./usage-summary"

const ranges = [7, 30, 90] as const

export function UsagePage() {
  const { t } = useTranslation()
  const [days, setDays] = useState<number>(30)
  const [data, setData] = useState<UsageResponse | null>(null)
  const [error, setError] = useState("")
  const [loading, setLoading] = useState(true)
  const [reloadKey, setReloadKey] = useState(0)

  useEffect(() => {
    let cancelled = false
    setLoading(true)
    setError("")
    setData(null)
    void getUsage(days)
      .then((result) => {
        if (!cancelled) setData(result)
      })
      .catch((err: unknown) => {
        if (!cancelled) {
          setError(err instanceof Error ? err.message : String(err))
        }
      })
      .finally(() => {
        if (!cancelled) setLoading(false)
      })
    return () => {
      cancelled = true
    }
  }, [days, reloadKey])

  return (
    <div className="flex h-full flex-col">
      <PageHeader
        title={t("navigation.usage")}
        subtitle={
          data
            ? t("usage.dateRange", { from: data.from, to: data.to })
            : undefined
        }
      >
        <SegmentedControl
          value={String(days)}
          onChange={(value) => setDays(Number(value))}
          ariaLabel={t("usage.rangeLabel")}
          options={ranges.map((range) => ({
            value: String(range),
            label: t("usage.days", { count: range }),
          }))}
        />
      </PageHeader>

      <div className="flex-1 overflow-y-auto p-4 sm:p-8">
        <div
          className="mx-auto flex max-w-6xl flex-col gap-8"
          aria-busy={loading}
        >
          {error ? (
            <UsageErrorState
              message={error}
              onRetry={() => setReloadKey((value) => value + 1)}
            />
          ) : loading ? (
            <UsageLoadingState />
          ) : data ? (
            <>
              <UsageSummary data={data} />
              {hasUsageActivity(data) ? (
                <>
                  <UsageDailyTrend daily={data.daily} />
                  <div className="grid gap-8 lg:grid-cols-2">
                    <UsageBreakdownTable
                      title={t("usage.byModel")}
                      rows={data.by_model}
                      label={(item) => item.model || item.model_id || "-"}
                    />
                    <UsageBreakdownTable
                      title={t("usage.byProvider")}
                      rows={data.by_provider}
                      label={(item) => item.provider || "-"}
                    />
                    <UsageBreakdownTable
                      title={t("usage.byChannel")}
                      rows={data.by_channel}
                      label={(item) => item.channel || "-"}
                    />
                    <UsageBreakdownTable
                      title={t("usage.byAgent")}
                      rows={data.by_agent}
                      label={(item) => item.agent_id || "-"}
                    />
                  </div>
                </>
              ) : (
                <UsageEmptyState days={days} />
              )}
            </>
          ) : null}
        </div>
      </div>
    </div>
  )
}
