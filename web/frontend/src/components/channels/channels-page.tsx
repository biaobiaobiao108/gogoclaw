import { IconChevronRight } from "@tabler/icons-react"
import { Link } from "@tanstack/react-router"
import { useTranslation } from "react-i18next"

import { getChannelDisplayName } from "@/components/channels/channel-display-name"
import { ChannelIcon } from "@/components/channels/channel-icons"
import { PageHeader } from "@/components/page-header"
import { Badge } from "@/components/ui/badge"
import { EmptyState, ErrorState, ListSkeleton } from "@/components/ui/states"
import { useChannelCatalog } from "@/hooks/use-channel-catalog"

export function ChannelsPage() {
  const { t } = useTranslation()
  const { channels, isLoading, error, refetch } = useChannelCatalog()

  return (
    <div className="flex h-full min-h-0 flex-col">
      <PageHeader title={t("navigation.channels")} />

      <div className="min-h-0 flex-1 overflow-auto px-4 py-6 sm:px-6">
        <div className="mx-auto flex w-full max-w-4xl flex-col gap-2">
          {isLoading ? (
            <ListSkeleton rows={5} />
          ) : error ? (
            <ErrorState
              title={t("channels.list.loadError")}
              description={error instanceof Error ? error.message : undefined}
              retryLabel={t("common.retry")}
              onRetry={() => void refetch()}
            />
          ) : channels.length === 0 ? (
            <EmptyState
              title={t("channels.list.empty")}
              description={t("channels.list.emptyDescription")}
            />
          ) : (
            channels.map((channel) => {
              const name = getChannelDisplayName(channel, t)
              const description = t(
                `channels.list.description.${channel.name}`,
                { defaultValue: t("channels.list.description.default") },
              )
              return (
                <Link
                  key={channel.name}
                  to="/channels/$name"
                  params={{ name: channel.name }}
                  className="border-border hover:bg-muted/40 focus-visible:ring-ring flex min-h-16 items-center gap-3 rounded-lg border px-4 py-3 transition-colors focus-visible:ring-2 focus-visible:outline-none"
                >
                  <span className="bg-muted text-foreground flex size-9 shrink-0 items-center justify-center rounded-md">
                    <ChannelIcon name={channel.name} className="size-5" />
                  </span>
                  <span className="min-w-0 flex-1">
                    <span className="text-foreground block truncate text-sm font-medium">
                      {name}
                    </span>
                    <span className="text-muted-foreground mt-0.5 block truncate text-xs">
                      {description}
                    </span>
                  </span>
                  <Badge variant={channel.enabled ? "secondary" : "outline"}>
                    {channel.enabled
                      ? t("channels.list.enabled")
                      : t("channels.list.disabled")}
                  </Badge>
                  <IconChevronRight
                    className="text-muted-foreground size-4 shrink-0"
                    aria-hidden="true"
                  />
                </Link>
              )
            })
          )}
        </div>
      </div>
    </div>
  )
}
