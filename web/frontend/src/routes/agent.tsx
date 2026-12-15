import {
  createFileRoute,
  Navigate,
  Outlet,
  useRouterState,
} from "@tanstack/react-router"

export const Route = createFileRoute("/agent")({
  component: AgentLayout,
})

function AgentLayout() {
  const pathname = useRouterState({
    select: (state) => state.location.pathname,
  })

  if (pathname === "/agent") {
    return <Navigate to="/settings" replace />
  }

  return <Outlet />
}
