import { IconFileInfo, IconTrash } from "@tabler/icons-react"
import { useTranslation } from "react-i18next"

import type { SkillSupportItem } from "@/api/skills"
import { Button } from "@/components/ui/button"

import { OriginBadge } from "./origin-badge"
import { getOriginLabel, getSkillOriginKind } from "./origin-utils"

interface SkillCardProps {
  skill: SkillSupportItem
  showOrigin?: boolean
  onView: () => void
  onDelete: () => void
}

export function SkillCard({
  skill,
  showOrigin = true,
  onView,
  onDelete,
}: SkillCardProps) {
  const { t } = useTranslation()
  const origin = getSkillOriginKind(skill)

  return (
    <article className="border-border/70 bg-card hover:border-border flex min-w-0 flex-col rounded-lg border p-4 transition-colors">
      <div className="flex min-w-0 flex-wrap items-start justify-between gap-2">
        <h3 className="text-foreground min-w-0 text-sm font-semibold break-words">
          {skill.name}
        </h3>
        {showOrigin && (
          <OriginBadge origin={origin} label={getOriginLabel(origin, t)} />
        )}
      </div>

      <p className="text-muted-foreground mt-2 line-clamp-2 flex-1 text-sm leading-5">
        {skill.description || t("pages.agent.skills.no_description")}
      </p>

      <div className="border-border/60 mt-3 flex flex-wrap items-center justify-between gap-2 border-t pt-3">
        <div className="text-muted-foreground min-w-0 flex-1 text-xs">
          {skill.registry_url ? (
            <a
              href={skill.registry_url}
              target="_blank"
              rel="noreferrer"
              className="text-primary hover:text-primary block truncate hover:underline hover:underline-offset-4"
              title={skill.registry_url}
            >
              {skill.registry_name || skill.registry_url}
            </a>
          ) : skill.registry_name ? (
            <span className="block truncate">{skill.registry_name}</span>
          ) : null}
        </div>
        <div className="flex shrink-0 items-center gap-1">
          <Button variant="ghost" size="sm" onClick={onView}>
            <IconFileInfo className="size-4" aria-hidden="true" />
            {t("pages.agent.skills.view")}
          </Button>
          {skill.source === "workspace" ? (
            <Button
              variant="ghost"
              size="sm"
              className="text-muted-foreground hover:bg-destructive/10 hover:text-destructive"
              onClick={onDelete}
            >
              <IconTrash className="size-4" aria-hidden="true" />
              {t("pages.agent.skills.delete")}
            </Button>
          ) : null}
        </div>
      </div>
    </article>
  )
}
