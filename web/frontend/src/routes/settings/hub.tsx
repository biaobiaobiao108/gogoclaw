import { createFileRoute, lazyRouteComponent } from "@tanstack/react-router"

export const Route = createFileRoute("/settings/hub")({
  component: lazyRouteComponent(
    () => import("@/components/agent/hub/hub-page"),
    "HubPage",
  ),
})
