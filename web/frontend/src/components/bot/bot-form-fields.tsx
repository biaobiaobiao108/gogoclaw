import { IconLoader2, IconRefresh } from "@tabler/icons-react"
import { useTranslation } from "react-i18next"

import type { ModelInfo } from "@/api/models"
import { BOT_AVATAR_PRESETS, BotAvatar } from "@/components/bot/bot-avatar"
import { Button } from "@/components/ui/button"
import { Label } from "@/components/ui/label"
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import { Skeleton } from "@/components/ui/skeleton"
import { Switch } from "@/components/ui/switch"

export interface CapabilityOption {
  name: string
  description?: string
  meta?: string
}

export function BotAvatarPicker({
  value,
  onChange,
}: {
  value: string
  onChange: (value: string) => void
}) {
  const { t } = useTranslation()
  return (
    <fieldset className="space-y-2">
      <legend className="text-sm font-medium">
        {t("workbench.bot.avatar")}
      </legend>
      <div className="grid max-w-md grid-cols-6 gap-2">
        {BOT_AVATAR_PRESETS.map((preset) => {
          const selected = value === preset.key
          return (
            <button
              key={preset.key}
              type="button"
              aria-label={`${t("workbench.bot.avatar")}: ${preset.key}`}
              aria-pressed={selected}
              onClick={() => onChange(preset.key)}
              className={`flex size-11 items-center justify-center rounded-xl border transition-[border-color,background-color,box-shadow] duration-[var(--motion-state)] outline-none focus-visible:ring-2 focus-visible:ring-[var(--ring)] focus-visible:ring-offset-2 focus-visible:ring-offset-[var(--background)] ${
                selected
                  ? "border-[var(--accent)] bg-[color-mix(in_oklab,var(--accent)_10%,transparent)]"
                  : "hover:bg-muted border-transparent bg-transparent"
              }`}
            >
              <BotAvatar botId="preview" avatar={preset.key} size="sm" />
            </button>
          )
        })}
      </div>
    </fieldset>
  )
}

function modelAliases(models: ModelInfo[]): { name: string; status: string }[] {
  const seen = new Set<string>()
  const result: { name: string; status: string }[] = []
  for (const model of models) {
    if (model.is_virtual || !model.model_name || seen.has(model.model_name)) {
      continue
    }
    seen.add(model.model_name)
    result.push({ name: model.model_name, status: model.status })
  }
  return result
}

export function BotModelSelect({
  value,
  onChange,
  models,
  loading,
  error,
  onRetry,
  id = "bot-model",
}: {
  value: string
  onChange: (value: string) => void
  models: ModelInfo[]
  loading: boolean
  error: boolean
  onRetry: () => void
  id?: string
}) {
  const { t } = useTranslation()
  const options = modelAliases(models)
  const hasCurrent =
    value === "" || options.some((option) => option.name === value)
  const inheritValue = "__inherit__"

  return (
    <div className="space-y-2">
      <Label htmlFor={id}>{t("workbench.bot.model")}</Label>
      {loading ? (
        <Skeleton className="h-10 w-full max-w-md rounded-md" />
      ) : error ? (
        <div className="text-destructive flex items-center gap-2 text-sm">
          <span>{t("workbench.bot.modelsFailed")}</span>
          <Button type="button" variant="ghost" size="sm" onClick={onRetry}>
            <IconRefresh className="size-3.5" />
            {t("common.retry")}
          </Button>
        </div>
      ) : (
        <Select
          value={value || inheritValue}
          onValueChange={(next) => onChange(next === inheritValue ? "" : next)}
        >
          <SelectTrigger id={id} className="h-10 w-full max-w-md">
            <SelectValue placeholder={t("workbench.bot.inheritModel")} />
          </SelectTrigger>
          <SelectContent position="popper">
            <SelectItem value={inheritValue}>
              {t("workbench.bot.inheritModel")}
            </SelectItem>
            {!hasCurrent ? (
              <SelectItem value={value}>
                {value} · {t("models.status.unknown")}
              </SelectItem>
            ) : null}
            {options.map((option) => (
              <SelectItem key={option.name} value={option.name}>
                {option.name} ·{" "}
                {t(`models.status.${option.status}` as const, {
                  defaultValue: option.status,
                })}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      )}
    </div>
  )
}

export function BotCapabilityEditor({
  id,
  label,
  inherit,
  onInheritChange,
  options,
  selected,
  onSelectedChange,
  loading,
  error,
  onRetry,
}: {
  id: string
  label: string
  inherit: boolean
  onInheritChange: (value: boolean) => void
  options: CapabilityOption[]
  selected: string[]
  onSelectedChange: (value: string[]) => void
  loading: boolean
  error: boolean
  onRetry: () => void
}) {
  const { t } = useTranslation()
  const selectedSet = new Set(selected)

  const toggle = (name: string, checked: boolean) => {
    if (checked) {
      onSelectedChange([...selected, name])
    } else {
      onSelectedChange(selected.filter((item) => item !== name))
    }
  }

  return (
    <fieldset className="space-y-3">
      <div className="flex items-center justify-between gap-3">
        <legend className="text-sm font-medium">{label}</legend>
        <label className="text-muted-foreground flex items-center gap-2 text-xs">
          <span>{t("workbench.bot.inheritGlobal")}</span>
          <Switch
            size="sm"
            checked={inherit}
            onCheckedChange={onInheritChange}
            aria-label={`${label}: ${t("workbench.bot.inheritGlobal")}`}
          />
        </label>
      </div>
      {!inherit && (
        <div className="border-border rounded-lg border p-3">
          {loading ? (
            <div className="space-y-2" aria-busy="true">
              {[0, 1, 2].map((index) => (
                <Skeleton key={index} className="h-7 w-full rounded-md" />
              ))}
            </div>
          ) : error ? (
            <div className="text-destructive flex items-center gap-2 text-sm">
              <span>{t("workbench.bot.capabilitiesFailed")}</span>
              <Button type="button" variant="ghost" size="sm" onClick={onRetry}>
                <IconRefresh className="size-3.5" />
                {t("common.retry")}
              </Button>
            </div>
          ) : options.length === 0 ? (
            <p className="text-muted-foreground text-sm">
              {t("workbench.bot.noCapabilities")}
            </p>
          ) : (
            <div className="max-h-64 space-y-1 overflow-y-auto pr-1">
              {options.map((option) => {
                const checkboxID = `${id}-${option.name}`
                return (
                  <label
                    key={option.name}
                    htmlFor={checkboxID}
                    className="hover:bg-muted/60 flex cursor-pointer items-start gap-2 rounded-md px-2 py-1.5"
                  >
                    <input
                      id={checkboxID}
                      type="checkbox"
                      checked={selectedSet.has(option.name)}
                      onChange={(event) =>
                        toggle(option.name, event.target.checked)
                      }
                      className="mt-0.5 size-4 shrink-0 accent-[var(--accent)]"
                    />
                    <span className="min-w-0 flex-1">
                      <span className="block text-sm break-words">
                        {option.name}
                      </span>
                      {option.description || option.meta ? (
                        <span className="text-muted-foreground block text-xs break-words">
                          {[option.meta, option.description]
                            .filter(Boolean)
                            .join(" · ")}
                        </span>
                      ) : null}
                    </span>
                  </label>
                )
              })}
            </div>
          )}
        </div>
      )}
    </fieldset>
  )
}

export function BotFormSavingLabel() {
  return (
    <IconLoader2 className="size-4 animate-spin motion-reduce:animate-none" />
  )
}
