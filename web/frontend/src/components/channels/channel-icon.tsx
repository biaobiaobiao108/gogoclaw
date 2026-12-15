import {
  IconBrandChrome,
  IconBrandDiscord,
  IconBrandQq,
  IconBrandTelegram,
  IconBrandWechat,
  IconPlug,
} from "@tabler/icons-react"
import type { ComponentType, CSSProperties } from "react"

function IconLark({ className }: { className?: string }) {
  return (
    <span
      className={className}
      aria-hidden="true"
      style={
        {
          display: "inline-block",
          backgroundColor: "currentColor",
          mask: "url(/public/lark.svg) center / contain no-repeat",
          WebkitMask: "url(/public/lark.svg) center / contain no-repeat",
        } as CSSProperties
      }
    />
  )
}

const CHANNEL_ICON_MAP: Record<
  string,
  ComponentType<{ className?: string }>
> = {
  feishu: IconLark,
  weixin: IconBrandWechat,
  discord: IconBrandDiscord,
  telegram: IconBrandTelegram,
  qq: IconBrandQq,
  pico: IconBrandChrome,
}

export function ChannelIcon({
  channel,
  className,
}: {
  channel: string
  className?: string
}) {
  const Icon = CHANNEL_ICON_MAP[channel] ?? IconPlug
  return <Icon className={className} />
}
