import { createFileRoute, lazyRouteComponent } from "@tanstack/react-router"

export const Route = createFileRoute("/channels/$name")({
  component: lazyRouteComponent(
    () => import("@/components/channels/channel-config-route"),
    "ChannelConfigRoute",
  ),
})
