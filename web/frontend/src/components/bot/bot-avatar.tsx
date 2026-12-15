import {
  IconBolt,
  IconCloud,
  IconCompass,
  IconDiamond,
  IconFlame,
  IconLeaf,
  IconMoon,
  IconOrbit,
  IconPlant2,
  IconSparkles,
  IconStar,
  IconWaveSine,
} from "@tabler/icons-react"
import type { ComponentType } from "react"

import type { BotStatus } from "@/api/workbench"
import { cn } from "@/lib/utils"

interface AvatarPreset {
  key: string
  icon: ComponentType<{ className?: string }>
  tone: string
}

export const BOT_AVATAR_PRESETS: AvatarPreset[] = [
  { key: "orbit", icon: IconOrbit, tone: "var(--avatar-violet)" },
  { key: "bolt", icon: IconBolt, tone: "var(--avatar-amber)" },
  { key: "cloud", icon: IconCloud, tone: "var(--avatar-slate)" },
  { key: "compass", icon: IconCompass, tone: "var(--avatar-teal)" },
  { key: "ember", icon: IconFlame, tone: "var(--avatar-rose)" },
  { key: "gem", icon: IconDiamond, tone: "var(--avatar-violet)" },
  { key: "leaf", icon: IconLeaf, tone: "var(--avatar-moss)" },
  { key: "moon", icon: IconMoon, tone: "var(--avatar-slate)" },
  { key: "moss", icon: IconPlant2, tone: "var(--avatar-moss)" },
  { key: "spark", icon: IconSparkles, tone: "var(--avatar-teal)" },
  { key: "star", icon: IconStar, tone: "var(--avatar-amber)" },
  { key: "wave", icon: IconWaveSine, tone: "var(--avatar-rose)" },
]

const PRESET_BY_KEY = new Map(
  BOT_AVATAR_PRESETS.map((preset) => [preset.key, preset]),
)

const sizeClasses = {
  xs: "size-6 rounded-md [&_svg]:size-3.5",
  sm: "size-8 rounded-lg [&_svg]:size-4",
  md: "size-10 rounded-xl [&_svg]:size-5",
  lg: "size-12 rounded-xl [&_svg]:size-6",
  xl: "size-16 rounded-2xl [&_svg]:size-8",
} as const

function fallbackAvatarKey(botId: string): string {
  let hash = 0
  for (const char of botId) {
    hash = (hash * 31 + char.codePointAt(0)!) >>> 0
  }
  return BOT_AVATAR_PRESETS[hash % BOT_AVATAR_PRESETS.length].key
}

function resolvePreset(
  avatar: string | undefined,
  botId: string,
): AvatarPreset {
  return (
    (avatar ? PRESET_BY_KEY.get(avatar) : undefined) ??
    PRESET_BY_KEY.get(fallbackAvatarKey(botId)) ??
    BOT_AVATAR_PRESETS[0]
  )
}

export function BotAvatar({
  botId,
  avatar,
  name,
  status,
  size = "md",
  label,
  className,
}: {
  botId: string
  avatar?: string
  name?: string
  status?: BotStatus
  size?: keyof typeof sizeClasses
  label?: string
  className?: string
}) {
  const preset = resolvePreset(avatar, botId)
  const Icon = preset.icon
  const accessibleLabel = label ?? (name ? `${name} avatar` : undefined)

  return (
    <span
      className={cn(
        "bot-avatar relative inline-flex shrink-0 items-center justify-center text-white shadow-xs",
        sizeClasses[size],
        className,
      )}
      style={{ backgroundColor: preset.tone }}
      data-status={status}
      role={accessibleLabel ? "img" : undefined}
      aria-label={accessibleLabel}
      aria-hidden={accessibleLabel ? undefined : true}
    >
      <Icon className="relative z-10" />
    </span>
  )
}
