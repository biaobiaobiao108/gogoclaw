import {
  IconAlertTriangle,
  IconCheck,
  IconLoader2,
  IconRefresh,
  IconTrash,
  IconUpload,
} from "@tabler/icons-react"
import { useRef, useState } from "react"
import { useTranslation } from "react-i18next"

import {
  type ChatProject,
  type ChatProjectFile,
  projectFileContentUrl,
} from "@/api/projects"
import { Button } from "@/components/ui/button"
import { cn } from "@/lib/utils"

const ACCEPTED_FILES =
  ".pdf,.docx,.xlsx,.pptx,.md,.markdown,.txt,.csv,.json,.go,.js,.jsx,.ts,.tsx,.py,.rs,.java,.kt,.kts,.c,.h,.cc,.cpp,.hpp,.cs,.rb,.php,.swift,.scala,.sh,.ps1,.sql,.html,.htm,.css,.scss,.yaml,.yml,.toml,.xml,.ini,.conf,.log"
const ACCEPTED_EXTENSIONS = new Set(ACCEPTED_FILES.split(","))

export interface PendingUpload {
  key: string
  file: File
  status: "uploading" | "failed"
  error?: string
}

interface ProjectFilesSectionProps {
  project: ChatProject
  files: ChatProjectFile[]
  retryingFiles: string[]
  pendingUploads: PendingUpload[]
  uploadError: string
  maxFileSize: number
  onAddFiles: (incoming: FileList | File[]) => void
  onRetryFile: (file: ChatProjectFile) => void
  onRemoveFile: (fileID: string) => void
  onRetryPending: (pending: PendingUpload) => void
  onRemovePending: (key: string) => void
}

export function isAcceptedProjectFile(file: File) {
  const extension = file.name.includes(".")
    ? file.name.slice(file.name.lastIndexOf(".")).toLowerCase()
    : ""
  return ACCEPTED_EXTENSIONS.has(extension)
}

export function formatProjectFileBytes(value: number) {
  if (value >= 1024 * 1024) return `${(value / (1024 * 1024)).toFixed(1)} MB`
  if (value >= 1024) return `${Math.round(value / 1024)} KB`
  return `${value} B`
}

export function ProjectFilesSection({
  project,
  files,
  retryingFiles,
  pendingUploads,
  uploadError,
  maxFileSize,
  onAddFiles,
  onRetryFile,
  onRemoveFile,
  onRetryPending,
  onRemovePending,
}: ProjectFilesSectionProps) {
  const { t } = useTranslation()
  const fileInputRef = useRef<HTMLInputElement>(null)
  const dragDepth = useRef(0)
  const [dragActive, setDragActive] = useState(false)

  return (
    <section className="space-y-2" aria-labelledby="project-files-title">
      <div className="flex items-center justify-between gap-3">
        <h3 id="project-files-title" className="text-sm font-medium">
          {t("chat.projectFiles")}
        </h3>
        <span className="text-muted-foreground text-xs">
          {t("chat.projectFileLimit", {
            size: formatProjectFileBytes(maxFileSize),
          })}
        </span>
      </div>
      <div
        className={cn(
          "border-border bg-muted/15 flex min-h-32 flex-col items-center justify-center gap-3 rounded-lg border border-dashed p-4 text-center transition-[background-color,border-color]",
          dragActive && "border-accent bg-accent/5",
        )}
        onDragEnter={(event) => {
          event.preventDefault()
          dragDepth.current += 1
          setDragActive(true)
        }}
        onDragOver={(event) => {
          event.preventDefault()
          event.dataTransfer.dropEffect = "copy"
        }}
        onDragLeave={(event) => {
          event.preventDefault()
          dragDepth.current = Math.max(0, dragDepth.current - 1)
          if (dragDepth.current === 0) setDragActive(false)
        }}
        onDrop={(event) => {
          event.preventDefault()
          dragDepth.current = 0
          setDragActive(false)
          onAddFiles(event.dataTransfer.files)
        }}
      >
        <IconUpload className="text-muted-foreground size-5" />
        <div className="space-y-1">
          <p className="text-sm">
            {dragActive
              ? t("chat.projectDropActive")
              : t("chat.projectDropIdle")}
          </p>
          <p className="text-muted-foreground text-xs">
            {t("chat.projectFileTypes")}
          </p>
        </div>
        <input
          ref={fileInputRef}
          type="file"
          multiple
          accept={ACCEPTED_FILES}
          className="sr-only"
          onChange={(event) => {
            if (event.target.files) onAddFiles(event.target.files)
            event.target.value = ""
          }}
        />
        <Button
          type="button"
          variant="outline"
          size="sm"
          onClick={() => fileInputRef.current?.click()}
        >
          {t("chat.chooseProjectFiles")}
        </Button>
      </div>
      {uploadError && (
        <p role="alert" className="text-destructive text-xs">
          {uploadError}
        </p>
      )}
      <div className="space-y-1.5" aria-live="polite">
        {pendingUploads.map((pending) => (
          <div
            key={pending.key}
            className="border-border flex min-h-12 items-center gap-3 rounded-md border px-3 py-2"
          >
            {pending.status === "uploading" ? (
              <IconLoader2 className="text-muted-foreground size-4 animate-spin motion-reduce:animate-none" />
            ) : (
              <IconAlertTriangle className="text-destructive size-4" />
            )}
            <div className="min-w-0 flex-1">
              <p className="truncate text-sm">{pending.file.name}</p>
              <p className="text-muted-foreground text-xs">
                {pending.status === "uploading"
                  ? t("chat.projectFileProcessing")
                  : pending.error || t("chat.projectFileFailed")}
              </p>
            </div>
            {pending.status === "failed" && (
              <Button
                type="button"
                variant="ghost"
                size="icon-sm"
                aria-label={t("chat.retryProjectFile")}
                onClick={() => onRetryPending(pending)}
              >
                <IconRefresh />
              </Button>
            )}
            <Button
              type="button"
              variant="ghost"
              size="icon-sm"
              aria-label={t("chat.removeProjectFile")}
              onClick={() => onRemovePending(pending.key)}
            >
              <IconTrash />
            </Button>
          </div>
        ))}
        {files.map((file) => (
          <div
            key={file.id}
            className="border-border flex min-h-12 items-center gap-3 rounded-md border px-3 py-2"
          >
            {file.status === "ready" ? (
              <IconCheck className="text-success size-4" />
            ) : file.status === "failed" || file.status === "interrupted" ? (
              <IconAlertTriangle className="text-destructive size-4" />
            ) : (
              <IconLoader2 className="text-muted-foreground size-4 animate-spin motion-reduce:animate-none" />
            )}
            <div className="min-w-0 flex-1">
              <p className="truncate text-sm">{file.filename}</p>
              <p className="text-muted-foreground text-xs">
                {file.status === "failed" && file.error
                  ? file.error
                  : t(`recovery.index.${file.status}`)}
              </p>
            </div>
            {(file.status === "ready" || file.indexed_at) && (
              <a
                href={projectFileContentUrl(project.id, file.id)}
                target="_blank"
                rel="noreferrer"
                className="text-muted-foreground hover:text-foreground focus-visible:ring-ring inline-flex min-h-8 items-center rounded-sm px-1 text-xs hover:underline focus-visible:ring-2 focus-visible:outline-none"
              >
                {t("chat.openProjectFile")}
              </a>
            )}
            <Button
              type="button"
              variant="ghost"
              size="icon-sm"
              aria-label={t("chat.retryProjectFile")}
              disabled={
                retryingFiles.includes(file.id) ||
                file.status === "processing" ||
                file.status === "reindexing"
              }
              onClick={() => onRetryFile(file)}
            >
              <IconRefresh />
            </Button>
            <Button
              type="button"
              variant="ghost"
              size="icon-sm"
              aria-label={t("chat.removeProjectFile")}
              onClick={() => onRemoveFile(file.id)}
            >
              <IconTrash />
            </Button>
          </div>
        ))}
        {pendingUploads.length === 0 && files.length === 0 && (
          <p className="text-muted-foreground py-2 text-xs">
            {t("chat.projectFilesEmpty")}
          </p>
        )}
      </div>
    </section>
  )
}
