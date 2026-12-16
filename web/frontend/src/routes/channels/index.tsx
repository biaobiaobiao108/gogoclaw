import { createFileRoute, lazyRouteComponent } from "@tanstack/react-router"

export const Route = createFileRoute("/channels/")({
  component: lazyRouteComponent(
    () => import("@/components/channels/channels-page"),
    "ChannelsPage",
  ),
})
