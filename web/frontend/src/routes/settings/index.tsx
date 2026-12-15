import { createFileRoute } from "@tanstack/react-router"

import { SettingsGeneralPage } from "@/components/settings/settings-general-page"

export const Route = createFileRoute("/settings/")({
  component: SettingsGeneralPage,
})
