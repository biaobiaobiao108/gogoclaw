import { createContext, useContext } from "react"

export interface WorkspaceShellContextValue {
  isChat: boolean
  chatRailCollapsed: boolean
  toggleChatRail: () => void
  chatHistorySlot: HTMLElement | null
  setChatHistorySlot: (element: HTMLElement | null) => void
  openCommandPalette: () => void
}

export const WorkspaceShellContext =
  createContext<WorkspaceShellContextValue | null>(null)

export function useWorkspaceShell() {
  const value = useContext(WorkspaceShellContext)
  if (!value) {
    throw new Error("useWorkspaceShell must be used inside AppLayout")
  }
  return value
}
