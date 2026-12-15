import { createFileRoute, redirect } from "@tanstack/react-router"

export const Route = createFileRoute("/channels/$name")({
  beforeLoad: ({ params }) => {
    throw redirect({
      to: "/settings/channels/$name",
      params: { name: params.name },
      replace: true,
    })
  },
})
