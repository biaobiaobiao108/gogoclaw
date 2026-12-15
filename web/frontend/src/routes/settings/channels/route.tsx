import { createFileRoute, Outlet } from "@tanstack/react-router"

export const Route = createFileRoute("/settings/channels")({
  component: SettingsChannelsLayout,
})

function SettingsChannelsLayout() {
  return <Outlet />
}
