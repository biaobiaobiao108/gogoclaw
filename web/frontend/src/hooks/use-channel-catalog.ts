import { useQuery } from "@tanstack/react-query"
import { useTranslation } from "react-i18next"

import { getAppConfig, getChannelsCatalog } from "@/api/channels"
import { buildChannelCatalogEntries } from "@/components/channels/channel-catalog-utils"
import { getChannelDisplayName } from "@/components/channels/channel-display-name"

export function useChannelCatalog() {
  const { t, i18n } = useTranslation()
  const language = (i18n.resolvedLanguage ?? i18n.language ?? "").toLowerCase()
  const query = useQuery({
    queryKey: ["channels", "catalog", "enabled"],
    queryFn: async () => {
      const [catalog, appConfig] = await Promise.all([
        getChannelsCatalog(),
        getAppConfig().catch(() => ({})),
      ])
      return {
        channels: buildChannelCatalogEntries(
          catalog.channels,
          appConfig,
          language,
          (channel) => getChannelDisplayName(channel, t),
        ),
      }
    },
  })

  return {
    channels: query.data?.channels ?? [],
    isLoading: query.isPending,
    error: query.error,
    refetch: () => query.refetch(),
  }
}
