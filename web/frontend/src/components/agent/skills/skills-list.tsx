import { IconSearch } from "@tabler/icons-react"
import { useTranslation } from "react-i18next"

import type { SkillSupportItem } from "@/api/skills"
import { EmptyState } from "@/components/ui/states"

import { OriginBadge } from "./origin-badge"
import { getOriginLabel } from "./origin-utils"
import { SkillCard } from "./skill-card"
import type { SkillGroupSection, SkillLayoutMode } from "./types"

interface SkillsListProps {
  sortedSkills: SkillSupportItem[]
  groupedSkills: SkillGroupSection[]
  layoutMode: SkillLayoutMode
  sourceFilter: string
  hasActiveFilters: boolean
  onViewSkill: (skill: SkillSupportItem) => void
  onDeleteSkill: (skill: SkillSupportItem) => void
}

export function SkillsList({
  sortedSkills,
  groupedSkills,
  layoutMode,
  sourceFilter,
  hasActiveFilters,
  onViewSkill,
  onDeleteSkill,
}: SkillsListProps) {
  const { t } = useTranslation()

  if (!sortedSkills.length) {
    return (
      <EmptyState
        icon={<IconSearch className="size-5" aria-hidden="true" />}
        title={
          hasActiveFilters
            ? t("pages.agent.skills.no_results")
            : t("pages.agent.skills.empty")
        }
      />
    )
  }

  if (layoutMode === "grouped" && sourceFilter === "all") {
    return (
      <div className="space-y-5">
        {groupedSkills.map((section) => (
          <div key={section.origin} className="space-y-3">
            <div className="flex items-baseline gap-2">
              <OriginBadge
                origin={section.origin}
                label={getOriginLabel(section.origin, t)}
              />
              <span className="text-muted-foreground text-xs">
                {section.skills.length}
              </span>
            </div>
            <div className="grid gap-3">
              {section.skills.map((skill) => (
                <SkillCard
                  key={`${skill.source}:${skill.name}`}
                  skill={skill}
                  showOrigin={false}
                  onView={() => onViewSkill(skill)}
                  onDelete={() => onDeleteSkill(skill)}
                />
              ))}
            </div>
          </div>
        ))}
      </div>
    )
  }

  return (
    <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
      {sortedSkills.map((skill) => (
        <SkillCard
          key={`${skill.source}:${skill.name}`}
          skill={skill}
          showOrigin={layoutMode !== "grouped" || sourceFilter !== "all"}
          onView={() => onViewSkill(skill)}
          onDelete={() => onDeleteSkill(skill)}
        />
      ))}
    </div>
  )
}
