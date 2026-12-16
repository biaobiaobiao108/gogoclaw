import type { AppConfig, SupportedChannel } from "@/api/channels"

export interface ChannelCatalogEntry extends SupportedChannel {
  enabled: boolean
}

function asRecord(value: unknown): Record<string, unknown> {
  if (value && typeof value === "object" && !Array.isArray(value)) {
    return value as Record<string, unknown>
  }
  return {}
}

export function isChannelEnabled(
  channel: SupportedChannel,
  appConfig: AppConfig | undefined,
): boolean {
  const channels = asRecord(asRecord(appConfig).channels)
  const channelConfig = asRecord(channels[channel.config_key])
  return channelConfig.enabled === true
}

export function buildChannelCatalogEntries(
  channels: readonly SupportedChannel[],
  appConfig: AppConfig | undefined,
  language: string,
  translateName: (channel: SupportedChannel) => string,
): ChannelCatalogEntry[] {
  const entries = channels.map((channel) => ({
    ...channel,
    enabled: isChannelEnabled(channel, appConfig),
  }))
  entries.sort((a, b) => {
    if (a.enabled !== b.enabled) return a.enabled ? -1 : 1
    const byName = translateName(a).localeCompare(translateName(b), language)
    return byName !== 0 ? byName : a.name.localeCompare(b.name)
  })
  return entries
}
