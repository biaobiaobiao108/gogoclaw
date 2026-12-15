import { createFileRoute, lazyRouteComponent } from "@tanstack/react-router"

export const Route = createFileRoute("/settings/tools")({
  component: lazyRouteComponent(
    () => import("@/components/agent/tools/tools-page"),
    "ToolsPage",
  ),
})
