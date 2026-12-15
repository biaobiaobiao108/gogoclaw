import { createFileRoute, redirect } from "@tanstack/react-router"

export const Route = createFileRoute("/agent/skills")({
  beforeLoad: () => {
    throw redirect({ to: "/settings/skills", replace: true })
  },
})
