import {
  IconCheck,
  IconFileInfo,
  IconLoader2,
  IconPlus,
} from "@tabler/icons-react"
import { useTranslation } from "react-i18next"

import {
  type SkillRegistrySearchResult,
  type SkillSupportItem,
} from "@/api/skills"
import { Button } from "@/components/ui/button"

export function MarketSkillCard({
  result,
  canInstall,
  installPending,
  installedSkill,
  onInstall,
  onViewInstalled,
}: {
  result: SkillRegistrySearchResult
  canInstall: boolean
  installPending: boolean
  installedSkill: SkillSupportItem | null
  onInstall: () => void
  onViewInstalled: () => void
}) {
  const { t } = useTranslation()
  const installDisabledReason = installPending
    ? t("pages.agent.skills.marketplace_installDisabled.installing")
    : result.installed
      ? t("pages.agent.skills.marketplace_installDisabled.installed")
      : !canInstall
        ? t("pages.agent.skills.marketplace_installDisabled.cannotInstall")
        : ""
  const installDisabled = !canInstall || result.installed || installPending
  const reasonId = `skill-install-reason-${result.registry_name}-${result.slug}`

  return (
    <article className="flex flex-col gap-3 py-4 sm:flex-row sm:items-start sm:justify-between sm:gap-5">
      <div className="min-w-0 flex-1">
        <div className="flex flex-wrap items-center gap-2">
          <h4 className="text-foreground min-w-0 text-sm font-semibold break-words">
            {result.display_name || result.slug}
          </h4>
          <span className="bg-muted text-muted-foreground inline-flex items-center rounded-sm px-2 py-0.5 text-xs font-medium">
            {result.registry_name}
          </span>
          {result.installed && (
            <span className="bg-success/10 text-success inline-flex items-center rounded-sm px-2 py-0.5 text-xs font-medium">
              {t("pages.agent.skills.marketplace_installed")}
            </span>
          )}
        </div>

        <p className="text-muted-foreground mt-1 font-mono text-xs break-all">
          {result.slug}
          {result.version ? ` · v${result.version}` : ""}
        </p>

        <p className="text-muted-foreground mt-2 line-clamp-3 text-sm leading-5">
          {result.summary}
        </p>

        {result.url && (
          <a
            href={result.url}
            target="_blank"
            rel="noreferrer"
            className="text-primary hover:text-primary mt-1.5 block truncate text-xs hover:underline hover:underline-offset-4"
            title={result.url}
          >
            {result.url}
          </a>
        )}

        {result.installed_name && (
          <p className="text-success mt-1.5 text-xs">
            {t("pages.agent.skills.marketplace_installed_hint", {
              name: result.installed_name,
            })}
          </p>
        )}
      </div>

      <div className="flex shrink-0 flex-wrap items-center gap-2 sm:flex-col sm:items-end">
        <Button
          size="sm"
          variant={result.installed ? "secondary" : "default"}
          disabled={installDisabled}
          onClick={onInstall}
          aria-describedby={installDisabled ? reasonId : undefined}
          title={installDisabled ? installDisabledReason : undefined}
        >
          {installPending ? (
            <IconLoader2 className="size-4 animate-spin" aria-hidden="true" />
          ) : result.installed ? (
            <IconCheck className="size-4" aria-hidden="true" />
          ) : (
            <IconPlus className="size-4" aria-hidden="true" />
          )}
          {result.installed
            ? t("pages.agent.skills.marketplace_installed")
            : t("pages.agent.skills.marketplace_install_action")}
        </Button>
        {installDisabled && (
          <span id={reasonId} className="sr-only">
            {installDisabledReason}
          </span>
        )}
        {result.installed && installedSkill && (
          <Button variant="outline" size="sm" onClick={onViewInstalled}>
            <IconFileInfo className="size-4" aria-hidden="true" />
            {t("pages.agent.skills.marketplace_view_installed")}
          </Button>
        )}
      </div>
    </article>
  )
}
