import { createFileRoute, redirect } from "@tanstack/react-router"

export const Route = createFileRoute("/agent/tools")({
  beforeLoad: () => {
    throw redirect({ to: "/settings/tools", replace: true })
  },
})
