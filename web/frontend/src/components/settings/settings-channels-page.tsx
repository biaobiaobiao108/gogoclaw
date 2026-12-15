import { IconChevronRight, IconRefresh } from "@tabler/icons-react"
import { Link } from "@tanstack/react-router"
import { useCallback, useEffect, useMemo, useState } from "react"
import { useTranslation } from "react-i18next"

import {
  type AppConfig,
  getAppConfig,
  getChannelsCatalog,
  type SupportedChannel,
} from "@/api/channels"
import { getChannelDisplayName } from "@/components/channels/channel-display-name"
import { ChannelIcon } from "@/components/channels/channel-icon"
import { PageHeader } from "@/components/page-header"
import { Button } from "@/components/ui/button"
import { Skeleton } from "@/components/ui/skeleton"

function isEnabled(channel: SupportedChannel, config: AppConfig): boolean {
  const channels = config.channel_list
  if (!channels || typeof channels !== "object" || Array.isArray(channels)) {
    return false
  }
  const entry = (channels as Record<string, unknown>)[channel.config_key]
  return (
    Boolean(entry) &&
    typeof entry === "object" &&
    !Array.isArray(entry) &&
    (entry as Record<string, unknown>).enabled === true
  )
}

export function SettingsChannelsPage() {
  const { t } = useTranslation()
  const [channels, setChannels] = useState<SupportedChannel[]>([])
  const [config, setConfig] = useState<AppConfig>({})
  const [loading, setLoading] = useState(true)
  const [failed, setFailed] = useState(false)

  const load = useCallback(() => {
    setLoading(true)
    setFailed(false)
    void Promise.all([
      getChannelsCatalog(),
      getAppConfig().catch(() => ({}) as AppConfig),
    ])
      .then(([catalog, appConfig]) => {
        setChannels(catalog.channels)
        setConfig(appConfig)
      })
      .catch(() => setFailed(true))
      .finally(() => setLoading(false))
  }, [])

  useEffect(load, [load])

  const ordered = useMemo(() => {
    return [...channels].sort((left, right) => {
      const leftEnabled = isEnabled(left, config)
      const rightEnabled = isEnabled(right, config)
      if (leftEnabled !== rightEnabled) return leftEnabled ? -1 : 1
      return getChannelDisplayName(left, t).localeCompare(
        getChannelDisplayName(right, t),
      )
    })
  }, [channels, config, t])

  return (
    <div className="flex h-full min-h-0 flex-col">
      <PageHeader title={t("settings.channels.title")}>
        <Button
          size="sm"
          variant="outline"
          onClick={load}
          disabled={loading}
          aria-label={t("sessionManagement.refresh")}
        >
          <IconRefresh className="size-3.5" />
          <span className="hidden sm:inline">
            {t("sessionManagement.refresh")}
          </span>
        </Button>
      </PageHeader>
      <div className="min-h-0 flex-1 overflow-y-auto px-4 py-6 sm:px-6">
        <div className="mx-auto w-full max-w-3xl space-y-5 pb-12">
          <p className="text-muted-foreground text-sm">
            {t("settings.channels.description")}
          </p>
          {loading ? (
            <div className="space-y-2" aria-busy="true">
              {[0, 1, 2].map((index) => (
                <Skeleton key={index} className="h-14 w-full rounded-xl" />
              ))}
            </div>
          ) : failed ? (
            <div role="alert" className="flex items-center gap-3 text-sm">
              <span>{t("settings.channels.failed")}</span>
              <Button size="sm" variant="outline" onClick={load}>
                {t("common.retry")}
              </Button>
            </div>
          ) : ordered.length === 0 ? (
            <p className="text-muted-foreground text-sm">
              {t("settings.channels.empty")}
            </p>
          ) : (
            <ul className="border-border divide-border divide-y overflow-hidden rounded-xl border">
              {ordered.map((channel) => {
                const enabled = isEnabled(channel, config)
                const name = getChannelDisplayName(channel, t)
                return (
                  <li key={channel.name}>
                    <Link
                      to="/settings/channels/$name"
                      params={{ name: channel.name }}
                      className="hover:bg-muted/50 focus-visible:bg-muted/50 flex items-center gap-3 px-4 py-3 transition-colors duration-[var(--motion-state)] outline-none focus-visible:ring-2 focus-visible:ring-[var(--ring)] focus-visible:ring-inset"
                    >
                      <ChannelIcon
                        channel={channel.name}
                        className="text-muted-foreground size-4 shrink-0"
                      />
                      <span className="min-w-0 flex-1">
                        <span className="flex flex-wrap items-center gap-x-2 gap-y-1">
                          <span className="text-sm font-medium">{name}</span>
                          <span className="text-muted-foreground inline-flex items-center gap-1.5 text-xs">
                            <span
                              aria-hidden="true"
                              className={`size-1.5 rounded-full ${
                                enabled
                                  ? "bg-success"
                                  : "bg-muted-foreground/50"
                              }`}
                            />
                            {enabled
                              ? t("settings.channels.enabled")
                              : t("settings.channels.disabled")}
                          </span>
                        </span>
                        <span className="text-muted-foreground mt-0.5 block font-mono text-xs">
                          {channel.config_key}
                        </span>
                      </span>
                      <IconChevronRight className="text-muted-foreground size-4 shrink-0" />
                    </Link>
                  </li>
                )
              })}
            </ul>
          )}
        </div>
      </div>
    </div>
  )
}
