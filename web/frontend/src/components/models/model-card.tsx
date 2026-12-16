import {
  IconArrowAutofitDown,
  IconEdit,
  IconKey,
  IconStar,
  IconStarFilled,
  IconTrash,
} from "@tabler/icons-react"
import { useTranslation } from "react-i18next"

import type { ModelInfo } from "@/api/models"
import { modelStatusLabel } from "@/components/models/model-status"
import { Button } from "@/components/ui/button"
import { cn } from "@/lib/utils"

interface ModelCardProps {
  model: ModelInfo
  onEdit: (model: ModelInfo) => void
  onSetDefault: (model: ModelInfo) => void
  onToggleFallback: (model: ModelInfo) => void
  onDelete: (model: ModelInfo) => void
  inFallbackChain: boolean
  isDefault: boolean
  defaultChainAllowed: boolean
  fallbackDefaultConflict: boolean
  deleteDisabled: boolean
}

export function ModelCard({
  model,
  onEdit,
  onSetDefault,
  onToggleFallback,
  onDelete,
  inFallbackChain,
  isDefault,
  defaultChainAllowed,
  fallbackDefaultConflict,
  deleteDisabled,
}: ModelCardProps) {
  const { t } = useTranslation()
  const status = model.status
  const statusLabel = modelStatusLabel(status, t)
  const canSetDefault = model.available && !isDefault && defaultChainAllowed
  const canUseInFallback =
    model.available &&
    !isDefault &&
    !fallbackDefaultConflict &&
    defaultChainAllowed

  const setDefaultLabel = t("models.action.setDefault")
  const setDefaultDisabledReason = (() => {
    if (!model.available)
      return t("models.action.setDefaultDisabled.unavailable")
    if (isDefault) return t("models.action.setDefaultDisabled.isDefault")
    if (model.is_virtual) return t("models.action.setDefaultDisabled.isVirtual")
    if (!defaultChainAllowed) {
      return t("models.action.setDefaultDisabled.unsupportedProvider")
    }
    return setDefaultLabel
  })()

  const editLabel = t("models.action.edit")
  const toggleFallbackLabel = inFallbackChain
    ? t("models.action.removeFromFallback")
    : t("models.action.addToFallback")
  const toggleFallbackDisabledReason = (() => {
    if (!model.available)
      return t("models.action.setDefaultDisabled.unavailable")
    if (model.is_virtual) return t("models.action.setDefaultDisabled.isVirtual")
    if (!defaultChainAllowed) {
      return t("models.action.setDefaultDisabled.unsupportedProvider")
    }
    if (isDefault || fallbackDefaultConflict)
      return t("models.action.addToFallbackDisabled.isDefault")
    return toggleFallbackLabel
  })()
  const deleteLabel = t("models.action.delete")
  const deleteDisabledReason = deleteDisabled
    ? t("models.action.deleteDisabled.isDefault")
    : deleteLabel
  const actionDisabledReason = isDefault
    ? deleteDisabled
      ? deleteDisabledReason
      : undefined
    : !canSetDefault
      ? setDefaultDisabledReason
      : !canUseInFallback
        ? toggleFallbackDisabledReason
        : deleteDisabled
          ? deleteDisabledReason
          : undefined
  const reasonId = `model-action-reason-${model.index}`

  return (
    <div
      className={cn(
        "group/card flex w-full flex-col gap-2 py-3 transition-colors sm:flex-row sm:items-center sm:justify-between sm:gap-4",
        !model.available && "opacity-75",
      )}
    >
      <div className="min-w-0 flex-1">
        <div className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1">
          <span
            className={[
              "size-2 shrink-0 rounded-full",
              isDefault
                ? "bg-success ring-2 ring-success/20"
                : status === "available"
                  ? "bg-success/80"
                  : status === "unreachable"
                    ? "bg-warning"
                    : "bg-muted-foreground/30",
            ].join(" ")}
            aria-hidden="true"
          />
          <span className="text-foreground min-w-0 truncate text-sm font-medium">
            {model.model_name}
          </span>
          <span className="text-muted-foreground shrink-0 text-xs">
            {statusLabel}
          </span>
          {isDefault && (
            <span className="bg-primary/10 text-primary shrink-0 rounded px-1.5 py-0.5 text-xs leading-none font-medium">
              {t("models.badge.default")}
            </span>
          )}
          {model.is_virtual && (
            <span className="bg-muted text-muted-foreground shrink-0 rounded px-1.5 py-0.5 text-xs leading-none font-medium">
              {t("models.badge.virtual")}
            </span>
          )}
        </div>

        {(model.model !== model.model_name ||
          (status === "available" && model.api_key)) && (
          <div className="text-muted-foreground mt-1 flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1 text-xs">
            {model.model !== model.model_name && (
              <span className="truncate font-mono">{model.model}</span>
            )}
            {status === "available" && model.api_key ? (
              <span className="flex min-w-0 items-center gap-1 font-mono">
                <IconKey className="size-3.5 shrink-0" aria-hidden="true" />
                <span className="truncate">{model.api_key}</span>
              </span>
            ) : null}
          </div>
        )}
      </div>

      <div className="flex shrink-0 items-center gap-0.5 self-end sm:self-center">
        {isDefault ? (
          <span
            className="text-warning flex size-8 items-center justify-center"
            aria-label={t("models.badge.default")}
            role="img"
          >
            <IconStarFilled className="size-4" />
          </span>
        ) : (
          <Button
            variant="ghost"
            size="icon-sm"
            className="text-muted-foreground hover:text-warning aria-disabled:cursor-not-allowed aria-disabled:opacity-50"
            onClick={() => canSetDefault && onSetDefault(model)}
            aria-disabled={!canSetDefault}
            aria-label={setDefaultLabel}
            aria-describedby={!canSetDefault ? reasonId : undefined}
            title={canSetDefault ? setDefaultLabel : setDefaultDisabledReason}
          >
            <IconStar className="size-4" />
          </Button>
        )}

        <Button
          variant="ghost"
          size="icon-sm"
          className="text-muted-foreground hover:text-foreground"
          onClick={() => onEdit(model)}
          aria-label={editLabel}
          title={editLabel}
        >
          <IconEdit className="size-4" />
        </Button>

        <Button
          variant="ghost"
          size="icon-sm"
          className="text-muted-foreground hover:text-foreground aria-disabled:cursor-not-allowed aria-disabled:opacity-50"
          onClick={() => canUseInFallback && onToggleFallback(model)}
          aria-disabled={!canUseInFallback}
          aria-label={toggleFallbackLabel}
          aria-describedby={!canUseInFallback ? reasonId : undefined}
          title={
            canUseInFallback
              ? toggleFallbackLabel
              : toggleFallbackDisabledReason
          }
        >
          <IconArrowAutofitDown
            className={["size-4", inFallbackChain ? "text-primary" : ""].join(
              " ",
            )}
          />
        </Button>

        <Button
          variant="ghost"
          size="icon-sm"
          onClick={() => !deleteDisabled && onDelete(model)}
          aria-disabled={deleteDisabled}
          aria-label={deleteLabel}
          aria-describedby={deleteDisabled ? reasonId : undefined}
          title={deleteDisabled ? deleteDisabledReason : deleteLabel}
          className="text-muted-foreground hover:bg-destructive/10 hover:text-destructive aria-disabled:cursor-not-allowed aria-disabled:opacity-50"
        >
          <IconTrash className="size-4" />
        </Button>
      </div>
      {actionDisabledReason && (
        <span id={reasonId} className="sr-only">
          {actionDisabledReason}
        </span>
      )}
    </div>
  )
}
