import type { ComponentProps, Dispatch, SetStateAction } from "react"
import { useTranslation } from "react-i18next"

import type { ChatProject } from "@/api/projects"
import type { SessionSummary } from "@/api/sessions"
import { ProjectSettingsDialog } from "@/components/chat/project-settings-dialog"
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
import {
  Dialog,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { Input } from "@/components/ui/input"
import type { useSessionHistory } from "@/hooks/use-session-history"

type ProjectSettingsDialogProps = ComponentProps<typeof ProjectSettingsDialog>

interface SessionHistoryDialogsProps {
  projectSettings: ChatProject | null | undefined
  setProjectSettings: Dispatch<SetStateAction<ChatProject | null | undefined>>
  onCreateProject: ProjectSettingsDialogProps["onCreate"]
  onUpdateProject: ProjectSettingsDialogProps["onUpdate"]
  onDeleteProject: ProjectSettingsDialogProps["onDelete"]
  deleteTarget: SessionSummary | null
  setDeleteTarget: Dispatch<SetStateAction<SessionSummary | null>>
  onDeleteSession: ReturnType<typeof useSessionHistory>["handleDeleteSession"]
  projectDeleteTarget: ChatProject | null
  setProjectDeleteTarget: Dispatch<SetStateAction<ChatProject | null>>
  projectDeletePending: boolean
  projectDeleteError: string
  setProjectDeleteError: Dispatch<SetStateAction<string>>
  confirmProjectDelete: () => Promise<void>
  renameTarget: SessionSummary | null
  setRenameTarget: Dispatch<SetStateAction<SessionSummary | null>>
  renameValue: string
  setRenameValue: Dispatch<SetStateAction<string>>
  saveRename: () => void
}

export function SessionHistoryDialogs({
  projectSettings,
  setProjectSettings,
  onCreateProject,
  onUpdateProject,
  onDeleteProject,
  deleteTarget,
  setDeleteTarget,
  onDeleteSession,
  projectDeleteTarget,
  setProjectDeleteTarget,
  projectDeletePending,
  projectDeleteError,
  setProjectDeleteError,
  confirmProjectDelete,
  renameTarget,
  setRenameTarget,
  renameValue,
  setRenameValue,
  saveRename,
}: SessionHistoryDialogsProps) {
  const { t } = useTranslation()

  return (
    <>
      <ProjectSettingsDialog
        open={projectSettings !== undefined}
        project={projectSettings ?? null}
        onOpenChange={(nextOpen) => {
          if (!nextOpen) setProjectSettings(undefined)
        }}
        onCreate={onCreateProject}
        onUpdate={onUpdateProject}
        onDelete={onDeleteProject}
      />

      <AlertDialog
        open={deleteTarget !== null}
        onOpenChange={(nextOpen) => {
          if (!nextOpen) setDeleteTarget(null)
        }}
      >
        <AlertDialogContent size="sm">
          <AlertDialogHeader>
            <AlertDialogTitle>{t("chat.deleteSessionTitle")}</AlertDialogTitle>
            <AlertDialogDescription>
              {t("chat.deleteSessionDescription", {
                title: deleteTarget?.title ?? "",
              })}
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>{t("common.cancel")}</AlertDialogCancel>
            <AlertDialogAction
              className="bg-destructive text-destructive-foreground hover:bg-destructive/90"
              onClick={() => {
                if (deleteTarget) onDeleteSession(deleteTarget.id)
                setDeleteTarget(null)
              }}
            >
              {t("chat.deleteSession")}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>

      <AlertDialog
        open={projectDeleteTarget !== null}
        onOpenChange={(nextOpen) => {
          if (!nextOpen && !projectDeletePending) {
            setProjectDeleteTarget(null)
            setProjectDeleteError("")
          }
        }}
      >
        <AlertDialogContent size="sm">
          <AlertDialogHeader>
            <AlertDialogTitle>{t("chat.deleteProjectTitle")}</AlertDialogTitle>
            <AlertDialogDescription>
              {t("chat.deleteProjectDescription", {
                name: projectDeleteTarget?.name ?? "",
              })}
            </AlertDialogDescription>
          </AlertDialogHeader>
          {projectDeleteError && (
            <p role="alert" className="text-destructive text-sm">
              {projectDeleteError}
            </p>
          )}
          <AlertDialogFooter>
            <AlertDialogCancel disabled={projectDeletePending}>
              {t("common.cancel")}
            </AlertDialogCancel>
            <AlertDialogAction
              className="bg-destructive text-destructive-foreground hover:bg-destructive/90"
              disabled={projectDeletePending}
              onClick={(event) => {
                event.preventDefault()
                void confirmProjectDelete()
              }}
            >
              {projectDeletePending
                ? t("chat.deletingProject")
                : t("chat.deleteProject")}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>

      <Dialog
        open={renameTarget !== null}
        onOpenChange={(nextOpen) => !nextOpen && setRenameTarget(null)}
      >
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{t("chat.renameSession")}</DialogTitle>
          </DialogHeader>
          <Input
            autoFocus
            value={renameValue}
            onChange={(event) => setRenameValue(event.target.value)}
            onKeyDown={(event) => {
              if (event.nativeEvent.isComposing) return
              if (event.key === "Enter") saveRename()
            }}
            aria-label={t("chat.renameSession")}
          />
          <DialogFooter>
            <Button variant="outline" onClick={() => setRenameTarget(null)}>
              {t("common.cancel")}
            </Button>
            <Button onClick={saveRename} disabled={!renameValue.trim()}>
              {t("common.save")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </>
  )
}
