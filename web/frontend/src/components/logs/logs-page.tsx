import { IconCopy, IconTextWrap, IconTrash } from "@tabler/icons-react"
import { useState } from "react"
import { useTranslation } from "react-i18next"

import { LogLevelSelect } from "@/components/logs/log-level-select"
import { LogsPanel } from "@/components/logs/logs-panel"
import { PageHeader } from "@/components/page-header"
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog"
import { Button } from "@/components/ui/button"
import { useCopyToClipboard } from "@/hooks/use-copy-to-clipboard"
import { useGateway } from "@/hooks/use-gateway"
import { useGatewayLogs } from "@/hooks/use-gateway-logs"
import { useLogWrapColumns } from "@/hooks/use-log-wrap-columns"

export function LogsPage() {
  const { t } = useTranslation()
  useGateway()
  const { clearLogs, clearing, logs } = useGatewayLogs()
  const { contentRef, measureRef, wrapColumns } = useLogWrapColumns()
  const { copy, isCopied } = useCopyToClipboard()
  const [wrap, setWrap] = useState(true)
  const [confirmClear, setConfirmClear] = useState(false)

  return (
    <div className="flex h-full min-h-0 flex-col">
      <PageHeader title={t("navigation.logs")}>
        <LogLevelSelect />

        <Button
          variant="outline"
          size="sm"
          aria-pressed={wrap}
          onClick={() => setWrap((current) => !current)}
        >
          <IconTextWrap className="size-4" aria-hidden="true" />
          {t("pages.logs.wrap")}
        </Button>

        <Button
          variant="outline"
          size="sm"
          onClick={() => void copy(logs.join("\n"))}
          disabled={logs.length === 0}
        >
          <IconCopy className="size-4" aria-hidden="true" />
          {isCopied ? t("pages.logs.copied") : t("pages.logs.copy")}
        </Button>

        <Button
          variant="destructive"
          size="sm"
          onClick={() => setConfirmClear(true)}
          disabled={logs.length === 0 || clearing}
        >
          <IconTrash className="size-4" aria-hidden="true" />
          {t("pages.logs.clear")}
        </Button>
      </PageHeader>

      <AlertDialog open={confirmClear} onOpenChange={setConfirmClear}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>{t("pages.logs.clear_title")}</AlertDialogTitle>
            <AlertDialogDescription>
              {t("pages.logs.clear_description")}
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>{t("common.cancel")}</AlertDialogCancel>
            <AlertDialogAction
              className="bg-destructive text-destructive-foreground hover:bg-destructive/90"
              onClick={() => {
                setConfirmClear(false)
                void clearLogs()
              }}
            >
              {t("pages.logs.clear_confirm")}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>

      <div className="flex min-h-0 flex-1 flex-col overflow-hidden p-4 sm:p-6">
        <LogsPanel
          logs={logs}
          wrap={wrap}
          wrapColumns={wrapColumns}
          contentRef={contentRef}
          measureRef={measureRef}
        />
      </div>
    </div>
  )
}
