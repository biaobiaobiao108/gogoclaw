import { useRouterState } from "@tanstack/react-router"
import type { ReactNode } from "react"
import { Toaster } from "sonner"

import { AppNavigation, ContextNavigation } from "@/components/app-navigation"
import { TourGuide } from "@/components/tour/tour-guide"
import { hasFirstUseState } from "@/lib/first-use"

export function AppLayout({ children }: { children: ReactNode }) {
  const path = useRouterState({ select: (state) => state.location.pathname })
  const isChat = path === "/chat"

  return (
    <div className={isChat ? "app-shell chat-only" : "app-shell"}>
      {!isChat && <AppNavigation />}
      <div className="app-workspace">
        {!isChat && <ContextNavigation />}
        <main className="flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden">
          {children}
        </main>
      </div>
      <Toaster position="bottom-center" />
      {!hasFirstUseState() && <TourGuide />}
    </div>
  )
}
