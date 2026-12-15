import { createFileRoute, lazyRouteComponent } from "@tanstack/react-router"

export const Route = createFileRoute("/settings/logs")({
  component: lazyRouteComponent(
    () => import("@/components/logs/logs-page"),
    "LogsPage",
  ),
})
