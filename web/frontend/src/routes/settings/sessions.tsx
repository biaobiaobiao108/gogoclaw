import { createFileRoute, lazyRouteComponent } from "@tanstack/react-router"

export const Route = createFileRoute("/settings/sessions")({
  component: lazyRouteComponent(
    () => import("@/components/session-management/sessions-page"),
    "SessionsPage",
  ),
})
