import {
  IconArchive,
  IconArchiveRestore,
  IconLoader2,
} from "@tabler/icons-react"
import { Link } from "@tanstack/react-router"
import { type RefObject, useEffect, useMemo, useState } from "react"
import { useTranslation } from "react-i18next"
import { toast } from "sonner"

import {
  archiveBot,
  type BotDetail,
  botModelPrimary,
  restoreBot,
  updateBot,
} from "@/api/workbench"
import { BotAvatar } from "@/components/bot/bot-avatar"
import {
  BotAvatarPicker,
  BotCapabilityEditor,
  BotFormSavingLabel,
  BotModelSelect,
} from "@/components/bot/bot-form-fields"
import { BotStatusBadge } from "@/components/bot/bot-status"
import { useBotOptions } from "@/components/bot/use-bot-options"
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
  AlertDialogTrigger,
} from "@/components/ui/alert-dialog"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from "@/components/ui/sheet"
import { Textarea } from "@/components/ui/textarea"
import { showSaveSuccessOrRestartToast } from "@/lib/restart-required"
import { refreshGatewayState } from "@/store/gateway"

export function BotSettingsSheet({
  bot,
  open,
  onOpenChange,
  onSaved,
  returnFocusRef,
}: {
  bot: BotDetail
  open: boolean
  onOpenChange: (open: boolean) => void
  onSaved: (bot: BotDetail) => void
  returnFocusRef?: RefObject<HTMLButtonElement | null>
}) {
  const { t } = useTranslation()
  const options = useBotOptions()
  const initialModel = botModelPrimary(bot.model)
  const [name, setName] = useState(bot.name)
  const [description, setDescription] = useState(bot.description ?? "")
  const [instructions, setInstructions] = useState(bot.instructions ?? "")
  const [avatar, setAvatar] = useState(bot.avatar ?? "")
  const [model, setModel] = useState(initialModel)
  const [toolsInherit, setToolsInherit] = useState(bot.tools === null)
  const [toolsSelected, setToolsSelected] = useState<string[]>(bot.tools ?? [])
  const [skillsInherit, setSkillsInherit] = useState(bot.skills === null)
  const [skillsSelected, setSkillsSelected] = useState<string[]>(
    bot.skills ?? [],
  )
  const [saving, setSaving] = useState(false)
  const [archiving, setArchiving] = useState(false)
  const [error, setError] = useState("")

  useEffect(() => {
    if (!open) return
    setName(bot.name)
    setDescription(bot.description ?? "")
    setInstructions(bot.instructions ?? "")
    setAvatar(bot.avatar ?? "")
    setModel(botModelPrimary(bot.model))
    setToolsInherit(bot.tools === null)
    setToolsSelected(bot.tools ?? [])
    setSkillsInherit(bot.skills === null)
    setSkillsSelected(bot.skills ?? [])
    setError("")
  }, [bot, open])

  const toolOptions = useMemo(
    () =>
      options.tools.map((tool) => ({
        name: tool.name,
        description: tool.description,
        meta: tool.status,
      })),
    [options.tools],
  )
  const skillOptions = useMemo(
    () =>
      options.skills.map((skill) => ({
        name: skill.name,
        description: skill.description,
        meta: skill.source,
      })),
    [options.skills],
  )

  const handleSave = async () => {
    if (!name.trim()) {
      setError(t("workbench.bot.nameRequired"))
      return
    }
    setSaving(true)
    setError("")
    try {
      const selectedModel = model
        ? typeof bot.model === "object" && bot.model
          ? { ...bot.model, primary: model }
          : model
        : null
      const updated = await updateBot(bot.id, {
        name: name.trim(),
        description: description.trim(),
        instructions,
        avatar,
        model: selectedModel,
        tools: toolsInherit ? null : toolsSelected,
        skills: skillsInherit ? null : skillsSelected,
      })
      const gateway = await refreshGatewayState({ force: true })
      showSaveSuccessOrRestartToast(
        t,
        t("workbench.bot.saved"),
        updated.name,
        gateway?.restartRequired === true,
      )
      onSaved(updated)
      onOpenChange(false)
    } catch (err) {
      setError(
        err instanceof Error ? err.message : t("workbench.bot.saveFailed"),
      )
    } finally {
      setSaving(false)
    }
  }

  const handleArchive = async () => {
    setArchiving(true)
    setError("")
    try {
      const updated = await archiveBot(bot.id)
      const gateway = await refreshGatewayState({ force: true })
      showSaveSuccessOrRestartToast(
        t,
        t("workbench.bot.archived"),
        updated.name,
        gateway?.restartRequired === true,
      )
      onSaved(updated)
      onOpenChange(false)
    } catch (err) {
      setError(
        err instanceof Error ? err.message : t("workbench.bot.archiveFailed"),
      )
    } finally {
      setArchiving(false)
    }
  }

  const handleRestore = async () => {
    setArchiving(true)
    setError("")
    try {
      const updated = await restoreBot(bot.id)
      toast.success(t("workbench.bot.restored"))
      onSaved(updated)
      onOpenChange(false)
    } catch (err) {
      setError(
        err instanceof Error ? err.message : t("workbench.bot.restoreFailed"),
      )
    } finally {
      setArchiving(false)
    }
  }

  return (
    <Sheet open={open} onOpenChange={onOpenChange}>
      <SheetContent
        side="right"
        className="flex w-full flex-col gap-0 p-0 sm:max-w-xl"
        onCloseAutoFocus={(event) => {
          const trigger = returnFocusRef?.current
          if (!trigger) return
          event.preventDefault()
          trigger.focus()
        }}
      >
        <SheetHeader className="border-border border-b pr-14">
          <div className="flex items-center gap-3">
            <BotAvatar
              botId={bot.id}
              avatar={avatar || bot.avatar}
              name={name || bot.name}
              status={bot.status}
              size="md"
            />
            <div className="min-w-0">
              <SheetTitle className="truncate text-base">
                {name || bot.name}
              </SheetTitle>
              <div className="mt-1 flex flex-wrap items-center gap-2 text-xs">
                <span className="text-muted-foreground font-mono">
                  {bot.id}
                </span>
                <BotStatusBadge status={bot.status} />
                {bot.archived ? (
                  <span className="text-muted-foreground">
                    {t("workbench.bot.archived")}
                  </span>
                ) : null}
              </div>
            </div>
          </div>
          <SheetDescription className="sr-only">
            {t("workbench.bot.settingsDescription")}
          </SheetDescription>
        </SheetHeader>

        <div className="min-h-0 flex-1 overflow-y-auto p-4 sm:p-6">
          <form
            id="bot-settings-form"
            className="space-y-6"
            onSubmit={(event) => {
              event.preventDefault()
              void handleSave()
            }}
          >
            {error ? (
              <div
                role="alert"
                className="border-destructive/30 bg-destructive/5 text-destructive rounded-lg border px-3 py-2 text-sm break-words"
              >
                {error}
              </div>
            ) : null}

            <fieldset disabled={bot.archived || saving} className="space-y-5">
              <div className="space-y-2">
                <Label htmlFor="bot-settings-name">
                  {t("workbench.bot.name")}
                </Label>
                <Input
                  id="bot-settings-name"
                  value={name}
                  onChange={(event) => setName(event.target.value)}
                  autoComplete="off"
                />
              </div>
              <div className="space-y-2">
                <Label htmlFor="bot-settings-description">
                  {t("workbench.bot.description")}
                </Label>
                <Input
                  id="bot-settings-description"
                  value={description}
                  onChange={(event) => setDescription(event.target.value)}
                  autoComplete="off"
                />
              </div>
              <div className="space-y-2">
                <Label htmlFor="bot-settings-instructions">
                  {t("workbench.bot.instructions")}
                </Label>
                <Textarea
                  id="bot-settings-instructions"
                  value={instructions}
                  onChange={(event) => setInstructions(event.target.value)}
                  className="min-h-36 resize-y"
                />
              </div>
              <BotAvatarPicker value={avatar} onChange={setAvatar} />
              <BotModelSelect
                id="bot-settings-model"
                value={model}
                onChange={setModel}
                models={options.models}
                loading={options.loading}
                error={options.error}
                onRetry={options.reload}
              />
              <BotCapabilityEditor
                id="bot-settings-tools"
                label={t("workbench.bot.tools")}
                inherit={toolsInherit}
                onInheritChange={(value) => {
                  setToolsInherit(value)
                  if (!value && toolsSelected.length === 0) {
                    setToolsSelected(options.tools.map((tool) => tool.name))
                  }
                }}
                options={toolOptions}
                selected={toolsSelected}
                onSelectedChange={setToolsSelected}
                loading={options.loading}
                error={options.error}
                onRetry={options.reload}
              />
              <BotCapabilityEditor
                id="bot-settings-skills"
                label={t("workbench.bot.skills")}
                inherit={skillsInherit}
                onInheritChange={(value) => {
                  setSkillsInherit(value)
                  if (!value && skillsSelected.length === 0) {
                    setSkillsSelected(options.skills.map((skill) => skill.name))
                  }
                }}
                options={skillOptions}
                selected={skillsSelected}
                onSelectedChange={setSkillsSelected}
                loading={options.loading}
                error={options.error}
                onRetry={options.reload}
              />
            </fieldset>

            {bot.role === "main" ? (
              <section className="border-border space-y-2 border-t pt-5">
                <h2 className="text-sm font-medium">
                  {t("workbench.bot.externalChannels")}
                </h2>
                {bot.channels && bot.channels.length > 0 ? (
                  <div className="flex flex-wrap gap-2">
                    {bot.channels.map((channel) => (
                      <span
                        key={channel}
                        className="bg-secondary text-secondary-foreground inline-flex h-7 items-center rounded-full px-2.5 text-xs"
                      >
                        {channel}
                      </span>
                    ))}
                  </div>
                ) : (
                  <p className="text-muted-foreground text-sm">
                    {t("workbench.bot.noChannels")}
                  </p>
                )}
                <Button variant="outline" size="sm" asChild>
                  <Link
                    to="/settings/channels"
                    onClick={() => onOpenChange(false)}
                  >
                    {t("workbench.bot.manageChannels")}
                  </Link>
                </Button>
              </section>
            ) : null}

            {bot.role === "internal" ? (
              <section className="border-border space-y-3 border-t pt-5">
                <h2 className="text-sm font-medium">
                  {bot.archived
                    ? t("workbench.bot.restoreTitle")
                    : t("workbench.bot.archiveTitle")}
                </h2>
                {bot.archived ? (
                  <Button
                    type="button"
                    variant="outline"
                    disabled={archiving}
                    onClick={() => void handleRestore()}
                  >
                    {archiving ? (
                      <IconLoader2 className="size-4 animate-spin motion-reduce:animate-none" />
                    ) : (
                      <IconArchiveRestore className="size-4" />
                    )}
                    {t("workbench.bot.restore")}
                  </Button>
                ) : (
                  <AlertDialog>
                    <AlertDialogTrigger asChild>
                      <Button
                        type="button"
                        variant="destructive"
                        disabled={archiving || saving}
                      >
                        <IconArchive className="size-4" />
                        {t("workbench.bot.archive")}
                      </Button>
                    </AlertDialogTrigger>
                    <AlertDialogContent>
                      <AlertDialogHeader>
                        <AlertDialogTitle>
                          {t("workbench.bot.archiveDialogTitle", {
                            name: bot.name,
                          })}
                        </AlertDialogTitle>
                        <AlertDialogDescription>
                          {t("workbench.bot.archiveDialogDescription")}
                        </AlertDialogDescription>
                      </AlertDialogHeader>
                      <AlertDialogFooter>
                        <AlertDialogCancel>
                          {t("common.cancel")}
                        </AlertDialogCancel>
                        <AlertDialogAction
                          onClick={() => void handleArchive()}
                          className="bg-destructive text-destructive-foreground hover:bg-destructive/90"
                        >
                          {t("workbench.bot.archive")}
                        </AlertDialogAction>
                      </AlertDialogFooter>
                    </AlertDialogContent>
                  </AlertDialog>
                )}
              </section>
            ) : null}
          </form>
        </div>

        {!bot.archived ? (
          <div className="border-border flex justify-end gap-2 border-t p-4">
            <Button
              type="button"
              variant="outline"
              disabled={saving}
              onClick={() => onOpenChange(false)}
            >
              {t("common.cancel")}
            </Button>
            <Button type="submit" form="bot-settings-form" disabled={saving}>
              {saving ? <BotFormSavingLabel /> : null}
              {saving ? t("common.saving") : t("common.save")}
            </Button>
          </div>
        ) : null}
      </SheetContent>
    </Sheet>
  )
}
