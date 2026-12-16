import { IconSearch } from "@tabler/icons-react"
import { type ReactNode, useContext } from "react"
import { useTranslation } from "react-i18next"

import { Button } from "@/components/ui/button"
import { WorkspaceShellContext } from "@/components/workspace-shell"
import { cn } from "@/lib/utils"

interface PageHeaderProps {
  leading?: ReactNode
  title: string
  subtitle?: string
  titleExtra?: ReactNode
  children?: ReactNode
  className?: string
}

export function PageHeader({
  leading,
  title,
  subtitle,
  titleExtra,
  children,
  className,
}: PageHeaderProps) {
  const { t } = useTranslation()
  const shell = useContext(WorkspaceShellContext)

  return (
    <header
      className={cn(
        "border-border bg-card z-30 flex shrink-0 flex-col gap-2 border-b px-4 py-2.5 sm:min-h-16 sm:flex-row sm:items-center sm:justify-between sm:gap-x-4 sm:px-6 sm:py-2 lg:px-8",
        className,
      )}
    >
      <div className="flex min-w-0 flex-1 items-center gap-3">
        {leading}
        <div className="min-w-0">
          <h1 className="text-foreground max-w-full truncate text-xl leading-8 font-semibold md:text-2xl">
            {title}
          </h1>
          {subtitle && (
            <p className="text-muted-foreground truncate text-xs leading-4">
              {subtitle}
            </p>
          )}
        </div>
        {titleExtra}
        {shell && (
          <Button
            variant="ghost"
            size="icon"
            className="ml-auto shrink-0 md:hidden"
            onClick={shell.openCommandPalette}
            aria-label={t("commandPalette.open")}
            title={t("commandPalette.open")}
          >
            <IconSearch className="size-4" aria-hidden="true" />
          </Button>
        )}
      </div>
      {children && (
        <div className="flex max-w-full shrink-0 flex-wrap items-center gap-2 sm:justify-end">
          {children}
        </div>
      )}
    </header>
  )
}
