import { useNavigate, useRouterState } from "@tanstack/react-router"
import {
  type ReactNode,
  useCallback,
  useEffect,
  useMemo,
  useState,
} from "react"
import { Toaster } from "sonner"

import { AppNavigation, MobileSectionNav } from "@/components/app-navigation"
import { CommandPalette } from "@/components/command-palette/command-palette"
import { isChatPath } from "@/components/navigation-model"
import { TourGuide } from "@/components/tour/tour-guide"
import {
  WorkspaceShellContext,
  type WorkspaceShellContextValue,
} from "@/components/workspace-shell"
import { hasFirstUseState } from "@/lib/first-use"

const CHAT_RAIL_STORAGE_KEY = "gogoclaw:chat-history-collapsed"

function readChatRailCollapsed() {
  try {
    return localStorage.getItem(CHAT_RAIL_STORAGE_KEY) === "true"
  } catch {
    return false
  }
}

export function AppLayout({ children }: { children: ReactNode }) {
  const path = useRouterState({ select: (state) => state.location.pathname })
  const navigate = useNavigate()
  const isChat = isChatPath(path)
  const [chatRailCollapsed, setChatRailCollapsed] = useState(
    readChatRailCollapsed,
  )
  const [chatHistorySlot, setChatHistorySlot] = useState<HTMLElement | null>(
    null,
  )
  const [commandPaletteOpen, setCommandPaletteOpen] = useState(false)

  const toggleChatRail = useCallback(() => {
    setChatRailCollapsed((previous) => {
      const next = !previous
      try {
        localStorage.setItem(CHAT_RAIL_STORAGE_KEY, String(next))
      } catch {}
      return next
    })
  }, [])

  const openCommandPalette = useCallback(() => {
    setCommandPaletteOpen(true)
  }, [])

  useEffect(() => {
    const handleKeyDown = (event: KeyboardEvent) => {
      if (event.repeat || !(event.metaKey || event.ctrlKey) || event.altKey) {
        return
      }
      const key = event.key.toLowerCase()
      if (key === "k" && !event.shiftKey) {
        event.preventDefault()
        setCommandPaletteOpen((open) => !open)
        return
      }
      if (key === "o" && event.shiftKey) {
        event.preventDefault()
        void (async () => {
          await navigate({ to: "/chat" })
          const { newChatSession } =
            await import("@/features/chat/controller-session")
          await newChatSession()
        })()
      }
    }
    window.addEventListener("keydown", handleKeyDown)
    return () => window.removeEventListener("keydown", handleKeyDown)
  }, [navigate])

  const shellValue = useMemo<WorkspaceShellContextValue>(
    () => ({
      isChat,
      chatRailCollapsed,
      toggleChatRail,
      chatHistorySlot,
      setChatHistorySlot,
      openCommandPalette,
    }),
    [
      isChat,
      chatRailCollapsed,
      toggleChatRail,
      chatHistorySlot,
      openCommandPalette,
    ],
  )

  return (
    <WorkspaceShellContext.Provider value={shellValue}>
      <div
        className={
          isChat && chatRailCollapsed
            ? "app-shell app-shell-no-rail"
            : "app-shell"
        }
      >
        <AppNavigation />
        <div className="app-workspace">
          <MobileSectionNav />
          <main className="flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden">
            {children}
          </main>
        </div>
        <Toaster position="bottom-center" mobileOffset={{ bottom: 72 }} />
        <CommandPalette
          open={commandPaletteOpen}
          onOpenChange={setCommandPaletteOpen}
        />
        {!hasFirstUseState() && <TourGuide />}
      </div>
    </WorkspaceShellContext.Provider>
  )
}
