import { IconLoader2 } from "@tabler/icons-react"
import { type FormEvent, useState } from "react"
import { useTranslation } from "react-i18next"

import { addOperatorInstruction } from "@/api/sessions"
import { Button } from "@/components/ui/button"
import { Textarea } from "@/components/ui/textarea"

export function ChannelInstructionComposer({
  sessionKey,
  onAdded,
}: {
  sessionKey: string
  onAdded: () => Promise<void> | void
}) {
  const { t } = useTranslation()
  const [value, setValue] = useState("")
  const [pending, setPending] = useState(false)
  const [error, setError] = useState("")

  const submit = async (event: FormEvent) => {
    event.preventDefault()
    const content = value.trim()
    if (!content || pending) return
    setPending(true)
    setError("")
    try {
      await addOperatorInstruction(sessionKey, content)
      setValue("")
      await onAdded()
    } catch (cause) {
      setError(
        cause instanceof Error
          ? cause.message
          : t("workbench.internalInstructionFailed"),
      )
    } finally {
      setPending(false)
    }
  }

  return (
    <form
      onSubmit={(event) => void submit(event)}
      className="bg-background border-border/60 shrink-0 border-t px-4 py-4 md:px-8"
    >
      <div className="mx-auto max-w-3xl space-y-2">
        <label htmlFor="channel-instruction" className="text-sm font-medium">
          {t("workbench.internalInstruction")}
        </label>
        <Textarea
          id="channel-instruction"
          value={value}
          onChange={(event) => setValue(event.target.value)}
          rows={3}
          placeholder={t("workbench.internalInstructionPlaceholder")}
          aria-describedby="channel-instruction-hint"
          disabled={pending}
        />
        <div className="flex items-end justify-between gap-4">
          <p
            id="channel-instruction-hint"
            className="text-muted-foreground text-xs"
          >
            {t("workbench.internalInstructionHint")}
          </p>
          <Button type="submit" size="sm" disabled={!value.trim() || pending}>
            {pending && (
              <IconLoader2 className="size-4 animate-spin motion-reduce:animate-none" />
            )}
            {t("workbench.internalInstructionSend")}
          </Button>
        </div>
        {error && (
          <p role="alert" className="text-destructive text-sm">
            {error}
          </p>
        )}
      </div>
    </form>
  )
}
