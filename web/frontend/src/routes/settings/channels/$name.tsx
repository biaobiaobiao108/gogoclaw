import { createFileRoute, lazyRouteComponent } from "@tanstack/react-router"

export const Route = createFileRoute("/settings/channels/$name")({
  component: ChannelRoute,
})

function ChannelRoute() {
  const { name } = Route.useParams()
  return <ChannelConfigPageLazy key={name} channelName={name} />
}

const ChannelConfigPageLazy = lazyRouteComponent(
  () => import("@/components/channels/channel-config-page"),
  "ChannelConfigPage",
)
