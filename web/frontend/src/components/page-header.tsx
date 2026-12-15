import type { ReactNode } from "react"

import { cn } from "@/lib/utils"

interface PageHeaderProps {
  leading?: ReactNode
  title: string
  titleExtra?: ReactNode
  children?: ReactNode
  className?: string
}

export function PageHeader({
  leading,
  title,
  titleExtra,
  children,
  className,
}: PageHeaderProps) {
  return (
    <div
      className={cn(
        "border-border bg-card z-30 flex min-h-16 shrink-0 items-center justify-between gap-4 border-b px-4 sm:px-6 lg:px-8",
        className,
      )}
    >
      <div className="flex min-w-0 items-center gap-3">
        {leading}
        <h1 className="text-foreground truncate text-xl leading-8 font-semibold whitespace-nowrap md:text-2xl">
          {title}
        </h1>
        {titleExtra}
      </div>
      {children && (
        <div className="flex shrink-0 items-center gap-2">{children}</div>
      )}
    </div>
  )
}
