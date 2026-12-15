import { createFileRoute, redirect } from "@tanstack/react-router"

export const Route = createFileRoute("/agent/hub")({
  beforeLoad: () => {
    throw redirect({ to: "/settings/hub", replace: true })
  },
})
