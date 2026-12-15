import { createFileRoute, redirect } from "@tanstack/react-router"

export const Route = createFileRoute("/config/raw")({
  beforeLoad: () => {
    throw redirect({ to: "/settings/raw", replace: true })
  },
})
