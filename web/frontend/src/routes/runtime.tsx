import { createFileRoute, lazyRouteComponent } from "@tanstack/react-router"

export const Route = createFileRoute("/runtime")({
  component: lazyRouteComponent(
    () => import("@/components/runtime/runtime-page"),
    "RuntimePage",
  ),
})
