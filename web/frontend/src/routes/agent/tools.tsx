import { createFileRoute, lazyRouteComponent } from "@tanstack/react-router"

export const Route = createFileRoute("/agent/tools")({
  validateSearch: (
    search: Record<string, unknown>,
  ): { tab?: "web-search" } => ({
    tab: search.tab === "web-search" ? "web-search" : undefined,
  }),
  component: AgentToolsRoute,
})

function AgentToolsRoute() {
  return <ToolsPageLazy />
}

const ToolsPageLazy = lazyRouteComponent(
  () => import("@/components/agent/tools/tools-page"),
  "ToolsPage",
)
