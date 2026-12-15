import { createFileRoute, Navigate } from "@tanstack/react-router"

export const Route = createFileRoute("/models")({
  validateSearch: (search: Record<string, unknown>): { setup?: true } => ({
    setup: search.setup === true ? (true as const) : undefined,
  }),
  component: ModelsRedirect,
})

function ModelsRedirect() {
  const search = Route.useSearch()
  return <Navigate to="/settings/models" search={search} replace />
}
