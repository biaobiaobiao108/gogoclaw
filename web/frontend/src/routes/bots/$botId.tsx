import { createFileRoute, lazyRouteComponent } from "@tanstack/react-router"

export const Route = createFileRoute("/bots/$botId")({
  component: BotRoute,
})

function BotRoute() {
  const { botId } = Route.useParams()
  return <BotPageLazy key={botId} botId={botId} />
}

const BotPageLazy = lazyRouteComponent(
  () => import("@/components/bot/bot-page"),
  "BotPage",
)
