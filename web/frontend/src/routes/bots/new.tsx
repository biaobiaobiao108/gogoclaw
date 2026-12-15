import { createFileRoute, lazyRouteComponent } from "@tanstack/react-router"

export const Route = createFileRoute("/bots/new")({
  component: lazyRouteComponent(
    () => import("@/components/bot/new-bot-page"),
    "NewBotPage",
  ),
})
