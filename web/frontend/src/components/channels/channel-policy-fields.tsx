import { IconCheck, IconRefresh } from "@tabler/icons-react"
import { useCallback, useEffect, useId, useRef, useState } from "react"
import { useTranslation } from "react-i18next"

import type { ChannelConfig } from "@/api/channels"
import { getProjects } from "@/api/projects"
import { getTools } from "@/api/tools"
import { getBots } from "@/api/workbench"
import { Button } from "@/components/ui/button"
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card"

interface ChannelPolicyFieldsProps {
  config: ChannelConfig
  onChange: (key: string, value: unknown) => void
}

interface PolicyOption {
  value: string
  label: string
}

function asStringArray(value: unknown): string[] {
  return Array.isArray(value)
    ? value.filter((item): item is string => typeof item === "string")
    : []
}

function sameValue(left: string, right: string): boolean {
  return left.trim().toLowerCase() === right.trim().toLowerCase()
}

function withSelectedOptions(
  options: PolicyOption[],
  selected: string[],
): PolicyOption[] {
  const merged = [...options]
  for (const value of selected) {
    if (!merged.some((option) => sameValue(option.value, value))) {
      merged.push({ value, label: value })
    }
  }
  return merged
}

interface PolicyOptionGroupProps {
  label: string
  hint: string
  emptyLabel: string
  options: PolicyOption[]
  selected: string[]
  onChange: (next: string[]) => void
}

function PolicyOptionGroup({
  label,
  hint,
  emptyLabel,
  options,
  selected,
  onChange,
}: PolicyOptionGroupProps) {
  const labelId = useId()
  const hintId = useId()
  const visibleOptions = withSelectedOptions(options, selected)

  const toggle = (value: string) => {
    if (selected.some((item) => sameValue(item, value))) {
      onChange(selected.filter((item) => !sameValue(item, value)))
      return
    }
    onChange([...selected, value])
  }

  return (
    <div className="space-y-2.5">
      <div className="space-y-1">
        <p id={labelId} className="text-sm font-medium">
          {label}
        </p>
        <p id={hintId} className="text-muted-foreground text-xs leading-normal">
          {hint}
        </p>
      </div>
      {visibleOptions.length === 0 ? (
        <p className="text-muted-foreground text-sm">{emptyLabel}</p>
      ) : (
        <div
          role="group"
          aria-labelledby={labelId}
          aria-describedby={hintId}
          className="flex flex-wrap gap-2"
        >
          {visibleOptions.map((option) => {
            const isSelected = selected.some((item) =>
              sameValue(item, option.value),
            )
            return (
              <Button
                key={option.value}
                type="button"
                size="sm"
                variant={isSelected ? "secondary" : "outline"}
                aria-pressed={isSelected}
                onClick={() => toggle(option.value)}
                className="h-auto min-h-8 max-w-full justify-start gap-1.5 px-2.5 py-1.5 text-left whitespace-normal"
              >
                {isSelected && <IconCheck className="size-3.5 shrink-0" />}
                <span className="min-w-0 break-words">{option.label}</span>
              </Button>
            )
          })}
        </div>
      )}
    </div>
  )
}

export function ChannelPolicyFields({
  config,
  onChange,
}: ChannelPolicyFieldsProps) {
  const { t } = useTranslation()
  const loadGenerationRef = useRef(0)
  const [bots, setBots] = useState<PolicyOption[]>([])
  const [tools, setTools] = useState<PolicyOption[]>([])
  const [projects, setProjects] = useState<PolicyOption[]>([])
  const [loading, setLoading] = useState(true)
  const [loadFailed, setLoadFailed] = useState(false)

  const loadOptions = useCallback(async () => {
    const generation = loadGenerationRef.current + 1
    loadGenerationRef.current = generation
    setLoading(true)
    setLoadFailed(false)
    try {
      const [botResult, toolResult, projectResult] = await Promise.all([
        getBots(),
        getTools(),
        getProjects(),
      ])
      if (loadGenerationRef.current !== generation) return
      setBots(
        botResult.items
          .filter((bot) => bot.role === "internal")
          .map((bot) => ({ value: bot.id, label: bot.name || bot.id })),
      )
      setTools(
        [
          ...new Map(
            toolResult.tools.map((tool) => [
              tool.name.toLowerCase(),
              { value: tool.name, label: tool.name },
            ]),
          ).values(),
        ].sort((left, right) => left.label.localeCompare(right.label)),
      )
      setProjects(
        projectResult
          .map((project) => ({ value: project.id, label: project.name }))
          .sort((left, right) => left.label.localeCompare(right.label)),
      )
    } catch {
      if (loadGenerationRef.current !== generation) return
      setLoadFailed(true)
    } finally {
      if (loadGenerationRef.current === generation) {
        setLoading(false)
      }
    }
  }, [])

  useEffect(() => {
    void loadOptions()
  }, [loadOptions])

  return (
    <Card>
      <CardHeader className="pb-0">
        <CardTitle className="text-sm font-medium">
          {t("channels.policy.title")}
        </CardTitle>
        <CardDescription>{t("channels.policy.description")}</CardDescription>
      </CardHeader>
      <CardContent className="space-y-6">
        {loading && (
          <p className="text-muted-foreground text-xs" role="status">
            {t("channels.policy.loading")}
          </p>
        )}
        {loadFailed && (
          <div
            role="alert"
            className="flex flex-wrap items-center justify-between gap-3 rounded-md border border-[var(--border)] px-3 py-2"
          >
            <p className="text-destructive text-sm">
              {t("channels.policy.loadError")}
            </p>
            <Button
              type="button"
              size="sm"
              variant="outline"
              onClick={() => void loadOptions()}
            >
              <IconRefresh className="size-3.5" />
              {t("channels.policy.retry")}
            </Button>
          </div>
        )}

        <PolicyOptionGroup
          label={t("channels.policy.botsLabel")}
          hint={t("channels.policy.botsHint")}
          emptyLabel={t("channels.policy.noBots")}
          options={bots}
          selected={asStringArray(config.internal_bots)}
          onChange={(value) => onChange("internal_bots", value)}
        />
        <PolicyOptionGroup
          label={t("channels.policy.toolsLabel")}
          hint={t("channels.policy.toolsHint")}
          emptyLabel={t("channels.policy.noTools")}
          options={tools}
          selected={asStringArray(config.allowed_tools)}
          onChange={(value) => onChange("allowed_tools", value)}
        />
        <PolicyOptionGroup
          label={t("channels.policy.projectsLabel")}
          hint={t("channels.policy.projectsHint")}
          emptyLabel={t("channels.policy.noProjects")}
          options={projects}
          selected={asStringArray(config.allowed_projects)}
          onChange={(value) => onChange("allowed_projects", value)}
        />
      </CardContent>
    </Card>
  )
}
