import {
  IconDatabase,
  IconLoader2,
  IconPlus,
  IconStar,
} from "@tabler/icons-react"
import { Link } from "@tanstack/react-router"
import { useTranslation } from "react-i18next"

import { PageHeader } from "@/components/page-header"
import { Button } from "@/components/ui/button"
import { StickyActionBar } from "@/components/ui/sticky-action-bar"

import { AddModelSheet } from "./add-model-sheet"
import { CatalogDialog } from "./catalog-dialog"
import { DefaultChainDialog } from "./default-chain-dialog"
import { DeleteModelDialog } from "./delete-model-dialog"
import { EditModelSheet } from "./edit-model-sheet"
import {
  ModelsDefaultChainCard,
  ModelsEmptyState,
} from "./models-page-sections"
import { ProviderSection } from "./provider-section"
import { useModelsPage } from "./use-models-page"

export function ModelsPage() {
  const { t } = useTranslation()
  const {
    models,
    setCatalogOpen,
    setDefaultChainOpen,
    setEditingModel,
    setDeletingModel,
    setAddOpen,
    setFallbackChainDraft,
    setup,
    defaultModelLabel,
    defaultModelEntryCount,
    defaultChainAllowedModelNames,
    fallbackDefaultConflictModelNames,
    providerOptions,
    loading,
    refreshing,
    fetchError,
    editingModel,
    deletingModel,
    addOpen,
    catalogOpen,
    defaultChainOpen,
    defaultModelDraft,
    defaultModelBaseline,
    fallbackChainDraft,
    savingChain,
    modelUpdatePending,
    addTriggerRef,
    pendingReferenceRenames,
    pendingModelUpdates,
    openAddSheet,
    chainDirty,
    fetchModels,
    refreshAfterModelChange,
    beginModelMutation,
    finishModelMutation,
    handleSetDefault,
    handleToggleFallback,
    moveFallback,
    handleSaveChain,
    handleResetChain,
    providerGroups,
  } = useModelsPage()

  return (
    <div className="flex h-full flex-col">
      <PageHeader title={t("navigation.models")}>
        <div className="flex flex-wrap items-center gap-2">
          <Button
            size="sm"
            variant="outline"
            className="gap-1.5"
            onClick={() => setCatalogOpen(true)}
            disabled={
              savingChain || modelUpdatePending || providerOptions.length === 0
            }
          >
            <IconDatabase className="size-4" />
            {t("models.catalog.button")}
          </Button>
          <Button
            size="sm"
            className="gap-1.5"
            onClick={openAddSheet}
            disabled={
              savingChain || modelUpdatePending || providerOptions.length === 0
            }
          >
            <IconPlus className="size-4" />
            {t("models.add.button")}
          </Button>
        </div>
      </PageHeader>

      <div className="min-h-0 flex-1 overflow-y-auto px-4 sm:px-6">
        <div className="pt-2">
          {setup && !loading && (
            <div className="border-border mb-4 flex flex-wrap items-center justify-between gap-3 border-b pb-4">
              <p className="text-sm">
                {t(
                  defaultModelBaseline
                    ? "firstUse.modelReady"
                    : "firstUse.modelSetup",
                )}
              </p>
              {defaultModelBaseline ? (
                <Button asChild size="sm">
                  <Link to="/chat">{t("firstUse.openChat")}</Link>
                </Button>
              ) : (
                providerOptions.length > 0 && (
                  <Button
                    size="sm"
                    onClick={openAddSheet}
                    disabled={modelUpdatePending || savingChain}
                  >
                    {t("models.add.button")}
                  </Button>
                )
              )}
            </div>
          )}
          {!defaultModelDraft && (
            <div className="text-muted-foreground flex items-center gap-1.5 text-sm">
              <span>{t("models.noDefaultHintPrefix")}</span>
              <IconStar className="size-3.5 shrink-0" />
              <span>{t("models.noDefaultHintSuffix")}</span>
            </div>
          )}
          <p className="text-muted-foreground mt-1 text-sm">
            {t("models.description")}
          </p>
          {!loading && (models.length > 0 || defaultModelDraft) && (
            <ModelsDefaultChainCard
              defaultModelLabel={defaultModelLabel}
              fallbackCount={fallbackChainDraft.length}
              onManage={() => setDefaultChainOpen(true)}
            />
          )}
          {!loading && providerOptions.length === 0 && (
            <p className="text-muted-foreground mt-1 text-sm">
              {t("models.providerCatalogUnavailable")}
            </p>
          )}
        </div>

        {loading && models.length === 0 && (
          <div className="flex items-center justify-center py-20">
            <IconLoader2 className="text-muted-foreground size-6 animate-spin" />
          </div>
        )}

        {fetchError && (
          <div className="bg-destructive/10 rounded-lg px-4 py-3 text-sm">
            <p className="text-destructive">{fetchError}</p>
            <div className="mt-3 flex items-center gap-2">
              <Button
                size="sm"
                variant="outline"
                onClick={() => {
                  void fetchModels()
                }}
              >
                {t("models.retry")}
              </Button>
            </div>
          </div>
        )}

        {!loading && !fetchError && providerGroups.length === 0 && (
          <ModelsEmptyState
            onOpenCatalog={() => setCatalogOpen(true)}
            onAddModel={openAddSheet}
          />
        )}

        {!loading && !fetchError && providerGroups.length > 0 && (
          <div
            aria-busy={refreshing || savingChain || modelUpdatePending}
            className="space-y-6 pb-8"
          >
            {providerGroups.map((providerGroup) => (
              <ProviderSection
                key={providerGroup.key}
                provider={providerGroup.provider}
                models={providerGroup.models}
                onEdit={setEditingModel}
                onSetDefault={handleSetDefault}
                onToggleFallback={handleToggleFallback}
                onDelete={setDeletingModel}
                fallbackChain={fallbackChainDraft}
                defaultModelName={defaultModelDraft}
                defaultModelEntryCount={defaultModelEntryCount}
                defaultChainAllowedModelNames={defaultChainAllowedModelNames}
                fallbackDefaultConflictModelNames={
                  fallbackDefaultConflictModelNames
                }
              />
            ))}
          </div>
        )}
      </div>

      <EditModelSheet
        model={editingModel}
        open={editingModel !== null}
        onClose={() => setEditingModel(null)}
        onUpdateStarted={() => {
          beginModelMutation()
          if (
            editingModel &&
            !pendingModelUpdates.current.some(
              (update) => update.index === editingModel.index,
            )
          ) {
            pendingModelUpdates.current.push({
              index: editingModel.index,
              from: editingModel.model_name,
              stableAliases: models
                .filter((model) => model.index !== editingModel.index)
                .map((model) => ({
                  index: model.index,
                  modelName: model.model_name,
                })),
            })
          }
        }}
        onUpdated={(referenceRename) => {
          if (referenceRename) {
            pendingReferenceRenames.current.push(referenceRename)
          }
          void refreshAfterModelChange()
        }}
        onSaved={() => {
          void refreshAfterModelChange()
        }}
        onUpdateSettled={finishModelMutation}
        providerOptions={providerOptions}
      />

      <AddModelSheet
        open={addOpen}
        onClose={() => setAddOpen(false)}
        returnFocusTo={addTriggerRef.current}
        onSaved={() => {
          void refreshAfterModelChange()
        }}
        onMutationStarted={beginModelMutation}
        onMutationSettled={finishModelMutation}
        existingModelNames={models.map((model) => model.model_name)}
        hasDefaultModel={defaultModelDraft !== ""}
        providerOptions={providerOptions}
      />

      <DeleteModelDialog
        model={deletingModel}
        isDefaultModel={
          deletingModel?.model_name === defaultModelDraft &&
          defaultModelEntryCount <= 1
        }
        onClose={() => setDeletingModel(null)}
        onDeleted={() => {
          void refreshAfterModelChange()
        }}
        onMutationStarted={beginModelMutation}
        onMutationSettled={finishModelMutation}
      />

      <CatalogDialog
        open={catalogOpen}
        onClose={() => setCatalogOpen(false)}
        onModelAdded={() => {
          void refreshAfterModelChange()
        }}
        onMutationStarted={beginModelMutation}
        onMutationSettled={finishModelMutation}
        providerOptions={providerOptions}
      />

      <DefaultChainDialog
        open={defaultChainOpen}
        onClose={() => setDefaultChainOpen(false)}
        models={models}
        defaultModelName={defaultModelDraft}
        fallbackChain={fallbackChainDraft}
        onMoveUp={(modelName) => {
          const index = fallbackChainDraft.indexOf(modelName)
          if (index > 0) {
            moveFallback(modelName, index - 1)
          }
        }}
        onMoveDown={(modelName) => {
          const index = fallbackChainDraft.indexOf(modelName)
          if (index !== -1 && index < fallbackChainDraft.length - 1) {
            moveFallback(modelName, index + 1)
          }
        }}
        onMoveTop={(modelName) => moveFallback(modelName, 0)}
        onMoveBottom={(modelName) =>
          moveFallback(modelName, Math.max(fallbackChainDraft.length - 1, 0))
        }
        onRemove={(modelName) =>
          setFallbackChainDraft((prev) =>
            prev.filter((item) => item !== modelName),
          )
        }
      />

      {chainDirty && (
        <StickyActionBar>
          <div className="min-w-0 flex-1">
            <p className="text-sm font-medium">
              {t("common.saveChangesTitle")}
            </p>
            <p className="text-muted-foreground text-xs">
              {t("models.defaultChain.unsaved")}
            </p>
          </div>
          <div className="flex items-center gap-2">
            <Button
              variant="outline"
              onClick={handleResetChain}
              disabled={savingChain || modelUpdatePending}
            >
              {t("common.reset")}
            </Button>
            <Button
              onClick={handleSaveChain}
              disabled={savingChain || modelUpdatePending}
            >
              {savingChain ? t("common.saving") : t("common.save")}
            </Button>
          </div>
        </StickyActionBar>
      )}
    </div>
  )
}
