import { createFileRoute, lazyRouteComponent } from "@tanstack/react-router"

export const Route = createFileRoute("/settings/skills")({
  component: lazyRouteComponent(
    () => import("@/components/agent/skills/skills-page"),
    "SkillsPage",
  ),
})
