import { useCallback, useEffect, useSyncExternalStore } from "react"

export type Theme = "light" | "dark"

const listeners = new Set<() => void>()
let currentTheme: Theme | null = null

function readStoredTheme(): Theme {
  if (typeof window === "undefined") return "light"
  try {
    const stored = localStorage.getItem("theme")
    return stored === "dark" ? "dark" : "light"
  } catch {
    return "light"
  }
}

function getThemeSnapshot(): Theme {
  if (currentTheme === null) {
    currentTheme = readStoredTheme()
  }
  return currentTheme
}

function subscribe(listener: () => void) {
  listeners.add(listener)
  return () => listeners.delete(listener)
}

function updateTheme(next: Theme) {
  currentTheme = next
  try {
    localStorage.setItem("theme", next)
  } catch {}
  listeners.forEach((listener) => listener())
}

function applyTheme(theme: Theme) {
  const root = document.documentElement
  if (theme === "dark") {
    root.classList.add("dark")
  } else {
    root.classList.remove("dark")
  }
  document
    .querySelector('meta[name="theme-color"]')
    ?.setAttribute("content", theme === "dark" ? "#1f2023" : "#e7e6e4")
}

export function useTheme() {
  const theme = useSyncExternalStore(
    subscribe,
    getThemeSnapshot,
    (): Theme => "light",
  )
  useEffect(() => {
    applyTheme(theme)
  }, [theme])

  const toggleTheme = useCallback(() => {
    updateTheme(getThemeSnapshot() === "dark" ? "light" : "dark")
  }, [])

  const setTheme = useCallback((next: Theme) => updateTheme(next), [])

  return { theme, setTheme, toggleTheme }
}
