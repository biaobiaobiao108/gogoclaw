import { useEffect, useRef, useState } from "react"
import { useTranslation } from "react-i18next"

import {
  type ChatProject,
  type ChatProjectFile,
  deleteProjectFile,
  getProject,
  reindexProjectFile,
  uploadProjectFile,
} from "@/api/projects"
import { getUploadConfig } from "@/api/sessions"
import {
  formatProjectFileBytes,
  isAcceptedProjectFile,
  type PendingUpload,
  ProjectFilesSection,
} from "@/components/chat/project-files-section"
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
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Textarea } from "@/components/ui/textarea"

interface ProjectSettingsDialogProps {
  open: boolean
  project: ChatProject | null
  onOpenChange: (open: boolean) => void
  onCreate: (name: string, instructions: string) => Promise<ChatProject>
  onUpdate: (
    id: string,
    input: { name: string; instructions: string },
  ) => Promise<ChatProject>
  onDelete: (id: string) => Promise<void>
}

export function ProjectSettingsDialog({
  open,
  project,
  onOpenChange,
  onCreate,
  onUpdate,
  onDelete,
}: ProjectSettingsDialogProps) {
  const { t } = useTranslation()
  const isCreating = project === null
  const currentProjectIdRef = useRef<string | null>(null)
  const [name, setName] = useState("")
  const [instructions, setInstructions] = useState("")
  const [files, setFiles] = useState<ChatProjectFile[]>([])
  const [retryingFiles, setRetryingFiles] = useState<string[]>([])
  const [pendingUploads, setPendingUploads] = useState<PendingUpload[]>([])
  const [loading, setLoading] = useState(false)
  const [loadFailed, setLoadFailed] = useState(false)
  const [reloadVersion, setReloadVersion] = useState(0)
  const [saving, setSaving] = useState(false)
  const [deleting, setDeleting] = useState(false)
  const [deleteOpen, setDeleteOpen] = useState(false)
  const [error, setError] = useState("")
  const [uploadError, setUploadError] = useState("")
  const [maxFileSize, setMaxFileSize] = useState(20 * 1024 * 1024)
  const projectID = project?.id
  const shouldPollFiles =
    retryingFiles.length === 0 &&
    files.some(
      (file) => file.status === "processing" || file.status === "reindexing",
    )

  useEffect(() => {
    if (!open || !projectID || !shouldPollFiles) return
    let cancelled = false
    let inFlight = false
    const timer = window.setInterval(async () => {
      if (inFlight) return
      inFlight = true
      try {
        const detail = await getProject(projectID)
        if (!cancelled && currentProjectIdRef.current === projectID) {
          setFiles(detail.files)
        }
      } catch {
        // A Launcher restart can briefly interrupt polling.
      } finally {
        inFlight = false
      }
    }, 2500)
    return () => {
      cancelled = true
      window.clearInterval(timer)
    }
  }, [open, projectID, shouldPollFiles])

  useEffect(() => {
    if (!open) {
      currentProjectIdRef.current = null
      return
    }
    currentProjectIdRef.current = project?.id ?? null
    setError("")
    setLoadFailed(false)
    setUploadError("")
    setPendingUploads([])
    setName(project?.name ?? "")
    setInstructions(project?.instructions ?? "")
    setFiles([])
    if (isCreating) {
      setLoading(false)
      return
    }
    let cancelled = false
    setLoading(true)
    void Promise.all([getProject(project.id), getUploadConfig()])
      .then(([detail, config]) => {
        if (cancelled) return
        setName(detail.name)
        setInstructions(detail.instructions)
        setFiles(detail.files)
        setMaxFileSize(config.max_media_size || 20 * 1024 * 1024)
      })
      .catch((loadError) => {
        if (!cancelled) {
          setLoadFailed(true)
          setError(
            loadError instanceof Error ? loadError.message : String(loadError),
          )
        }
      })
      .finally(() => {
        if (!cancelled) setLoading(false)
      })
    return () => {
      cancelled = true
    }
  }, [
    isCreating,
    open,
    project?.id,
    project?.name,
    project?.instructions,
    reloadVersion,
  ])

  useEffect(() => {
    if (!open) return
    const blockWindowDrop = (event: DragEvent) => {
      if (event.dataTransfer?.types.includes("Files")) event.preventDefault()
    }
    window.addEventListener("dragover", blockWindowDrop)
    window.addEventListener("drop", blockWindowDrop)
    return () => {
      window.removeEventListener("dragover", blockWindowDrop)
      window.removeEventListener("drop", blockWindowDrop)
    }
  }, [open])

  const save = async () => {
    const trimmedName = name.trim()
    if (!trimmedName || saving) return
    setSaving(true)
    setError("")
    try {
      if (isCreating) {
        await onCreate(trimmedName, instructions)
      } else {
        await onUpdate(project.id, { name: trimmedName, instructions })
      }
      onOpenChange(false)
    } catch (saveError) {
      setError(
        saveError instanceof Error ? saveError.message : String(saveError),
      )
    } finally {
      setSaving(false)
    }
  }

  const uploadOne = async (pending: PendingUpload) => {
    if (!project) return
    const projectID = project.id
    setPendingUploads((previous) =>
      previous.map((item) =>
        item.key === pending.key
          ? { ...item, status: "uploading", error: undefined }
          : item,
      ),
    )
    try {
      const uploaded = await uploadProjectFile(project.id, pending.file)
      if (currentProjectIdRef.current !== projectID) return
      setFiles((previous) => [
        ...previous.filter((item) => item.id !== uploaded.id),
        uploaded,
      ])
      setPendingUploads((previous) =>
        previous.filter((item) => item.key !== pending.key),
      )
    } catch (uploadFailure) {
      if (currentProjectIdRef.current !== projectID) return
      setPendingUploads((previous) =>
        previous.map((item) =>
          item.key === pending.key
            ? {
                ...item,
                status: "failed",
                error:
                  uploadFailure instanceof Error
                    ? uploadFailure.message
                    : String(uploadFailure),
              }
            : item,
        ),
      )
    }
  }

  const addFiles = (incoming: FileList | File[]) => {
    if (!project) return
    const accepted: File[] = []
    const rejected: string[] = []
    for (const file of Array.from(incoming)) {
      if (!isAcceptedProjectFile(file)) {
        rejected.push(t("chat.projectFileUnsupported", { name: file.name }))
      } else if (file.size > maxFileSize) {
        rejected.push(
          t("chat.projectFileTooLarge", {
            name: file.name,
            limit: formatProjectFileBytes(maxFileSize),
          }),
        )
      } else {
        accepted.push(file)
      }
    }
    setUploadError(rejected.join(" "))
    const pending = accepted.map((file, index) => ({
      key: `${Date.now()}-${index}-${file.name}`,
      file,
      status: "uploading" as const,
    }))
    setPendingUploads((previous) => [...previous, ...pending])
    for (const item of pending) void uploadOne(item)
  }

  const retryFile = async (file: ChatProjectFile) => {
    if (!project || retryingFiles.includes(file.id)) return
    const projectID = project.id
    setRetryingFiles((previous) => [...previous, file.id])
    setFiles((previous) =>
      previous.map((item) =>
        item.id === file.id ? { ...item, status: "reindexing" } : item,
      ),
    )
    try {
      const updated = await reindexProjectFile(project.id, file.id)
      if (currentProjectIdRef.current !== projectID) return
      setFiles((previous) =>
        previous.map((item) => (item.id === updated.id ? updated : item)),
      )
    } catch (retryError) {
      if (currentProjectIdRef.current !== projectID) return
      setFiles((previous) =>
        previous.map((item) => (item.id === file.id ? file : item)),
      )
      setUploadError(
        retryError instanceof Error ? retryError.message : String(retryError),
      )
    } finally {
      setRetryingFiles((previous) => previous.filter((id) => id !== file.id))
    }
  }

  const removeFile = async (fileID: string) => {
    if (!project) return
    const projectID = project.id
    try {
      await deleteProjectFile(project.id, fileID)
      if (currentProjectIdRef.current !== projectID) return
      setFiles((previous) => previous.filter((file) => file.id !== fileID))
    } catch (removeError) {
      if (currentProjectIdRef.current !== projectID) return
      setUploadError(
        removeError instanceof Error
          ? removeError.message
          : String(removeError),
      )
    }
  }

  const confirmDelete = async () => {
    if (!project || deleting) return
    setDeleting(true)
    setError("")
    try {
      await onDelete(project.id)
      setDeleteOpen(false)
      onOpenChange(false)
    } catch (deleteFailure) {
      setError(
        deleteFailure instanceof Error
          ? deleteFailure.message
          : String(deleteFailure),
      )
    } finally {
      setDeleting(false)
    }
  }

  return (
    <>
      <Dialog open={open} onOpenChange={onOpenChange}>
        <DialogContent className="max-h-[calc(100svh-2rem)] overflow-y-auto sm:max-w-2xl">
          <DialogHeader>
            <DialogTitle>
              {isCreating ? t("chat.newProject") : t("chat.projectSettings")}
            </DialogTitle>
            <DialogDescription>
              {t("chat.projectSettingsDescription")}
            </DialogDescription>
          </DialogHeader>

          {loading ? (
            <div className="space-y-4" aria-busy="true">
              <div className="bg-muted/50 h-9 animate-pulse rounded-md motion-reduce:animate-none" />
              <div className="bg-muted/50 h-28 animate-pulse rounded-md motion-reduce:animate-none" />
              <div className="bg-muted/50 h-24 animate-pulse rounded-md motion-reduce:animate-none" />
            </div>
          ) : (
            <div className="space-y-6">
              <div className="grid gap-2 sm:grid-cols-[220px_minmax(0,1fr)] sm:gap-6">
                <Label htmlFor="project-name">{t("chat.projectName")}</Label>
                <div className="min-w-0">
                  <Input
                    id="project-name"
                    value={name}
                    maxLength={64}
                    onChange={(event) => setName(event.target.value)}
                    autoFocus
                    className="max-w-[448px]"
                  />
                </div>
              </div>

              <div className="grid gap-2 sm:grid-cols-[220px_minmax(0,1fr)] sm:gap-6">
                <Label htmlFor="project-instructions">
                  {t("chat.projectInstructions")}
                </Label>
                <div className="min-w-0">
                  <Textarea
                    id="project-instructions"
                    value={instructions}
                    maxLength={16000}
                    rows={6}
                    onChange={(event) => setInstructions(event.target.value)}
                    placeholder={t("chat.projectInstructionsPlaceholder")}
                    className="min-h-28 max-w-[448px] resize-y"
                  />
                </div>
              </div>

              {!isCreating && project && (
                <ProjectFilesSection
                  project={project}
                  files={files}
                  retryingFiles={retryingFiles}
                  pendingUploads={pendingUploads}
                  uploadError={uploadError}
                  maxFileSize={maxFileSize}
                  onAddFiles={addFiles}
                  onRetryFile={(file) => void retryFile(file)}
                  onRemoveFile={(fileID) => void removeFile(fileID)}
                  onRetryPending={(pending) => void uploadOne(pending)}
                  onRemovePending={(key) =>
                    setPendingUploads((previous) =>
                      previous.filter((item) => item.key !== key),
                    )
                  }
                />
              )}
              {error && (
                <div
                  role="alert"
                  className="text-destructive flex flex-wrap items-center justify-between gap-3 text-sm"
                >
                  <span>{error}</span>
                  {loadFailed && (
                    <Button
                      type="button"
                      variant="outline"
                      size="sm"
                      onClick={() => setReloadVersion((value) => value + 1)}
                    >
                      {t("common.retry")}
                    </Button>
                  )}
                </div>
              )}
            </div>
          )}

          <DialogFooter className="items-center sm:justify-between">
            <div>
              {!isCreating && project && (
                <Button
                  type="button"
                  variant="destructive"
                  onClick={() => setDeleteOpen(true)}
                >
                  {t("chat.deleteProject")}
                </Button>
              )}
            </div>
            <div className="flex flex-col-reverse gap-2 sm:flex-row">
              <Button
                type="button"
                variant="outline"
                onClick={() => onOpenChange(false)}
              >
                {t("common.cancel")}
              </Button>
              <Button
                type="button"
                disabled={!name.trim() || saving || loading || loadFailed}
                onClick={() => void save()}
              >
                {saving
                  ? t("chat.savingProject")
                  : isCreating
                    ? t("chat.createProject")
                    : t("common.save")}
              </Button>
            </div>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <AlertDialog open={deleteOpen} onOpenChange={setDeleteOpen}>
        <AlertDialogContent size="sm">
          <AlertDialogHeader>
            <AlertDialogTitle>{t("chat.deleteProjectTitle")}</AlertDialogTitle>
            <AlertDialogDescription>
              {t("chat.deleteProjectDescription", {
                name: project?.name ?? "",
              })}
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel disabled={deleting}>
              {t("common.cancel")}
            </AlertDialogCancel>
            <AlertDialogAction
              className="bg-destructive text-destructive-foreground hover:bg-destructive/90"
              disabled={deleting}
              onClick={(event) => {
                event.preventDefault()
                void confirmDelete()
              }}
            >
              {deleting ? t("chat.deletingProject") : t("chat.deleteProject")}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </>
  )
}
