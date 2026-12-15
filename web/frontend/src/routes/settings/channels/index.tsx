import { createFileRoute } from "@tanstack/react-router"

import { SettingsChannelsPage } from "@/components/settings/settings-channels-page"

export const Route = createFileRoute("/settings/channels/")({
  component: SettingsChannelsPage,
})
