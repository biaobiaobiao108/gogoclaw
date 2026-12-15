import { createFileRoute } from "@tanstack/react-router"

import { SettingsArchivedBotsPage } from "@/components/settings/settings-archived-bots-page"

export const Route = createFileRoute("/settings/bots")({
  component: SettingsArchivedBotsPage,
})
