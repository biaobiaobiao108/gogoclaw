import { useParams } from "@tanstack/react-router"

import { ChannelConfigPage } from "./channel-config-page"

export function ChannelConfigRoute() {
  const { name } = useParams({ from: "/channels/$name" })
  return <ChannelConfigPage channelName={name} />
}
