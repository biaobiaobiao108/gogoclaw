import { createFileRoute, lazyRouteComponent } from "@tanstack/react-router"

export const Route = createFileRoute("/chat")({
  validateSearch: (search: Record<string, unknown>): { session?: string } =>
    typeof search.session === "string" && search.session.trim() !== ""
      ? { session: search.session }
      : {},
  component: lazyRouteComponent(
    () => import("@/components/chat/chat-page"),
    "ChatPage",
  ),
})
