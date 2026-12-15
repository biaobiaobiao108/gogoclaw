import { createFileRoute, lazyRouteComponent } from "@tanstack/react-router"

export const Route = createFileRoute("/settings/config")({
  component: lazyRouteComponent(
    () => import("@/components/config/config-page"),
    "ConfigPage",
  ),
})
