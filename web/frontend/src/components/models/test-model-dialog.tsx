import { IconLoader2, IconPlugConnected, IconX } from "@tabler/icons-react"
import { useState } from "react"
import { useTranslation } from "react-i18next"

import {
  type ModelInfo,
  testModel,
  testModelInline,
  type TestModelInlineRequest,
} from "@/api/models"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"

export interface TestInlineParams {
  provider: string
  model: string
  apiBase: string
  apiKey: string

  proxy?: string
  customHeadersJson?: string

  modelIndex?: number
}

interface TestModelDialogProps {
  model: ModelInfo | null
  open: boolean
  onClose: () => void
  inlineParams?: TestInlineParams
}

interface TestResult {
  success: boolean
  latency_ms: number
  status: string
  error?: string
}

function isStringRecord(value: unknown): value is Record<string, string> {
  return (
    value !== null &&
    typeof value === "object" &&
    !Array.isArray(value) &&
    Object.values(value).every((item) => typeof item === "string")
  )
}

export function TestModelDialog({
  model,
  open,
  onClose,
  inlineParams,
}: TestModelDialogProps) {
  const { t } = useTranslation()
  const [testing, setTesting] = useState(false)
  const [result, setResult] = useState<TestResult | null>(null)

  const handleTest = async () => {
    setTesting(true)
    setResult(null)
    try {
      let customHeaders: Record<string, string> | undefined
      if (inlineParams?.customHeadersJson?.trim()) {
        try {
          const parsed = JSON.parse(inlineParams.customHeadersJson) as unknown
          if (!isStringRecord(parsed)) {
            throw new Error("invalid custom headers")
          }
          customHeaders = parsed
        } catch {
          throw new Error(
            t("models.field.customHeaders") +
              ": " +
              t("models.field.invalidJson"),
          )
        }
      }
      let res: TestResult
      if (inlineParams) {
        const req: TestModelInlineRequest = {
          provider: inlineParams.provider,
          model: inlineParams.model,
          api_base: inlineParams.apiBase || undefined,
          api_key: inlineParams.apiKey || undefined,
          proxy: inlineParams.proxy ?? "",
          custom_headers: customHeaders,

          model_index: inlineParams.modelIndex,
        }
        res = await testModelInline(req)
      } else if (model) {
        res = await testModel(model.index)
      } else {
        return
      }
      setResult(res)
    } catch (e) {
      setResult({
        success: false,
        latency_ms: 0,
        status: "error",
        error: e instanceof Error ? e.message : t("models.test.testFailed"),
      })
    } finally {
      setTesting(false)
    }
  }

  const handleClose = () => {
    setResult(null)
    onClose()
  }

  // Display info: prefer inline params, fall back to saved model
  const displayModelName = inlineParams?.model || model?.model_name || ""
  const displayModel = inlineParams?.model || model?.model || ""
  const displayApiBase = inlineParams?.apiBase || model?.api_base || ""
  const canTest = !!(inlineParams || model)

  return (
    <Dialog open={open} onOpenChange={(v) => !v && handleClose()}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle className="flex items-center gap-2">
            <IconPlugConnected className="size-5" />
            {t("models.test.title")}
          </DialogTitle>
          <DialogDescription>{t("models.test.description")}</DialogDescription>
        </DialogHeader>

        {canTest && (
          <div className="space-y-3">
            <div className="bg-muted/50 rounded-lg p-3 text-sm">
              <div>
                <span className="text-muted-foreground">
                  {t("models.test.modelLabel")}{" "}
                </span>
                <span className="font-mono">{displayModelName}</span>
              </div>
              <div>
                <span className="text-muted-foreground">
                  {t("models.test.identifierLabel")}{" "}
                </span>
                <span className="font-mono">{displayModel}</span>
              </div>
              {displayApiBase && (
                <div>
                  <span className="text-muted-foreground">
                    {t("models.test.endpointLabel")}{" "}
                  </span>
                  <span className="font-mono text-xs">{displayApiBase}</span>
                </div>
              )}
            </div>

            {!result && !testing && (
              <Button onClick={handleTest} className="w-full">
                <IconPlugConnected className="size-4" />
                {t("models.test.testConnection")}
              </Button>
            )}

            {testing && (
              <div className="text-muted-foreground flex items-center justify-center gap-2 py-6">
                <IconLoader2 className="size-5 animate-spin" />
                <span>{t("models.test.testing")}</span>
              </div>
            )}

            {result && (
              <div
                className={`rounded-lg p-4 text-sm ${
                  result.success
                    ? "bg-success/10 text-success"
                    : "bg-destructive/10 text-destructive"
                }`}
              >
                {result.success ? (
                  <div className="space-y-1">
                    <div className="font-medium">
                      {t("models.test.success")}
                    </div>
                    <div className="text-xs opacity-80">
                      {t("models.test.responseTime", { ms: result.latency_ms })}
                    </div>
                  </div>
                ) : (
                  <div className="space-y-1">
                    <div className="flex items-center gap-1 font-medium">
                      <IconX className="size-4" />
                      {t("models.test.failed")}
                    </div>
                    <div className="text-xs opacity-80">
                      {result.error ||
                        t("models.test.status", { status: result.status })}
                    </div>
                  </div>
                )}
              </div>
            )}
          </div>
        )}

        <DialogFooter>
          <Button variant="ghost" onClick={handleClose}>
            {t("common.cancel")}
          </Button>
          {result && (
            <Button variant="outline" onClick={handleTest}>
              {t("models.test.testAgain")}
            </Button>
          )}
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
