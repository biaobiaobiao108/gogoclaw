import { IconArrowLeft } from "@tabler/icons-react"
import { Link, useNavigate } from "@tanstack/react-router"
import { type FormEvent, useMemo, useState } from "react"
import { useTranslation } from "react-i18next"

import { createBot } from "@/api/workbench"
import {
  BotAvatarPicker,
  BotCapabilityEditor,
  BotFormSavingLabel,
  BotModelSelect,
} from "@/components/bot/bot-form-fields"
import { useBotOptions } from "@/components/bot/use-bot-options"
import { PageHeader } from "@/components/page-header"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Textarea } from "@/components/ui/textarea"
import { showSaveSuccessOrRestartToast } from "@/lib/restart-required"
import { refreshGatewayState } from "@/store/gateway"

const BOT_ID_PATTERN = /^[a-z0-9][a-z0-9_-]{0,31}$/

export function NewBotPage() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const options = useBotOptions()
  const [id, setId] = useState("")
  const [name, setName] = useState("")
  const [description, setDescription] = useState("")
  const [instructions, setInstructions] = useState("")
  const [avatar, setAvatar] = useState("orbit")
  const [model, setModel] = useState("")
  const [toolsInherit, setToolsInherit] = useState(true)
  const [toolsSelected, setToolsSelected] = useState<string[]>([])
  const [skillsInherit, setSkillsInherit] = useState(true)
  const [skillsSelected, setSkillsSelected] = useState<string[]>([])
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState("")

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

  const handleSubmit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    const normalizedID = id.trim().toLowerCase()
    if (!BOT_ID_PATTERN.test(normalizedID)) {
      setError(t("workbench.bot.idInvalid"))
      return
    }
    if (!name.trim()) {
      setError(t("workbench.bot.nameRequired"))
      return
    }
    setSaving(true)
    setError("")
    try {
      const created = await createBot({
        id: normalizedID,
        name: name.trim(),
        description: description.trim(),
        instructions,
        avatar,
        model: model || null,
        tools: toolsInherit ? null : toolsSelected,
        skills: skillsInherit ? null : skillsSelected,
      })
      const gateway = await refreshGatewayState({ force: true })
      showSaveSuccessOrRestartToast(
        t,
        t("workbench.bot.created"),
        created.name,
        gateway?.restartRequired === true,
      )
      await navigate({
        to: "/bots/$botId",
        params: { botId: created.id },
      })
    } catch (err) {
      setError(
        err instanceof Error ? err.message : t("workbench.bot.createFailed"),
      )
    } finally {
      setSaving(false)
    }
  }

  return (
    <div className="flex h-full min-h-0 flex-col">
      <PageHeader
        title={t("workbench.bot.new")}
        leading={
          <Button variant="ghost" size="icon-sm" asChild>
            <Link to="/bots" aria-label={t("workbench.bot.backToList")}>
              <IconArrowLeft className="size-4" />
            </Link>
          </Button>
        }
      />
      <div className="min-h-0 flex-1 overflow-y-auto p-4 sm:p-8">
        <form
          onSubmit={handleSubmit}
          className="mx-auto max-w-2xl space-y-6 pb-12"
        >
          {error ? (
            <div
              role="alert"
              className="border-destructive/30 bg-destructive/5 text-destructive rounded-lg border px-3 py-2 text-sm break-words"
            >
              {error}
            </div>
          ) : null}

          <div className="grid gap-5 sm:grid-cols-2">
            <div className="space-y-2">
              <Label htmlFor="new-bot-id">{t("workbench.bot.id")}</Label>
              <Input
                id="new-bot-id"
                value={id}
                onChange={(event) => setId(event.target.value.toLowerCase())}
                placeholder="research"
                autoComplete="off"
                pattern="[a-z0-9][a-z0-9_\-]{0,31}"
                required
                aria-describedby="new-bot-id-hint"
              />
              <p id="new-bot-id-hint" className="text-muted-foreground text-xs">
                {t("workbench.bot.idHint")}
              </p>
            </div>
            <div className="space-y-2">
              <Label htmlFor="new-bot-name">{t("workbench.bot.name")}</Label>
              <Input
                id="new-bot-name"
                value={name}
                onChange={(event) => setName(event.target.value)}
                autoComplete="off"
                required
              />
            </div>
          </div>

          <div className="space-y-2">
            <Label htmlFor="new-bot-description">
              {t("workbench.bot.description")}
            </Label>
            <Input
              id="new-bot-description"
              value={description}
              onChange={(event) => setDescription(event.target.value)}
              autoComplete="off"
            />
          </div>

          <div className="space-y-2">
            <Label htmlFor="new-bot-instructions">
              {t("workbench.bot.instructions")}
            </Label>
            <Textarea
              id="new-bot-instructions"
              value={instructions}
              onChange={(event) => setInstructions(event.target.value)}
              className="min-h-36 resize-y"
            />
          </div>

          <BotAvatarPicker value={avatar} onChange={setAvatar} />
          <BotModelSelect
            id="new-bot-model"
            value={model}
            onChange={setModel}
            models={options.models}
            loading={options.loading}
            error={options.error}
            onRetry={options.reload}
          />
          <BotCapabilityEditor
            id="new-bot-tools"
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
            id="new-bot-skills"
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

          <div className="flex justify-end gap-2">
            <Button variant="outline" type="button" asChild>
              <Link to="/bots">{t("common.cancel")}</Link>
            </Button>
            <Button type="submit" disabled={saving}>
              {saving ? <BotFormSavingLabel /> : null}
              {saving ? t("common.saving") : t("workbench.bot.create")}
            </Button>
          </div>
        </form>
      </div>
    </div>
  )
}
