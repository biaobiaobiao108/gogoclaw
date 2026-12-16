import type { ReactNode } from "react"

import { cn } from "@/lib/utils"

export function StickyActionBar({
  children,
  className,
}: {
  children: ReactNode
  className?: string
}) {
  return (
    <div
      className={cn(
        "border-border/70 bg-background/95 supports-backdrop-filter:bg-background/80 shrink-0 border-t px-4 py-3 backdrop-blur sm:px-6",
        className,
      )}
    >
      <div className="mx-auto flex w-full max-w-4xl flex-wrap items-center justify-between gap-3">
        {children}
      </div>
    </div>
  )
}
