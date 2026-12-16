import { useSearch } from "@tanstack/react-router"
import {
  type MouseEvent,
  useCallback,
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
} from "react"
import { useTranslation } from "react-i18next"
import { toast } from "sonner"

import {
  getModels,
  type ModelInfo,
  type ModelProviderOption,
  type ModelReferenceRename,
  updateDefaultChain,
} from "@/api/models"
import { showSaveSuccessOrRestartToast } from "@/lib/restart-required"
import { refreshGatewayState } from "@/store/gateway"

import {
  deriveModelUpdateRenames,
  modelNameAllowedInDefaultChain,
  modelReferenceIdentity,
  rebaseDefaultChainDraft,
  sortModelList,
} from "./model-list-logic"
import {
  deriveDefaultChainState,
  groupModelsByProvider,
} from "./model-page-state"
import { getProviderCatalogMap } from "./provider-registry"

export function useModelsPage() {
  const { t } = useTranslation()
  const { setup } = useSearch({ from: "/models" })
  const [models, setModels] = useState<ModelInfo[]>([])
  const [providerOptions, setProviderOptions] = useState<ModelProviderOption[]>(
    [],
  )
  const [defaultProvider, setDefaultProvider] = useState("openai")
  const [loading, setLoading] = useState(true)
  const [refreshing, setRefreshing] = useState(false)
  const [fetchError, setFetchError] = useState("")

  const [editingModel, setEditingModel] = useState<ModelInfo | null>(null)
  const [deletingModel, setDeletingModel] = useState<ModelInfo | null>(null)
  const [addOpen, setAddOpen] = useState(false)
  const [catalogOpen, setCatalogOpen] = useState(false)
  const [defaultChainOpen, setDefaultChainOpen] = useState(false)
  const [defaultModelDraft, setDefaultModelDraft] = useState("")
  const [defaultModelBaseline, setDefaultModelBaseline] = useState("")
  const [fallbackChainDraft, setFallbackChainDraft] = useState<string[]>([])
  const [fallbackChainBaseline, setFallbackChainBaseline] = useState<string[]>(
    [],
  )
  const [savingChain, setSavingChain] = useState(false)
  const [modelUpdatePending, setModelUpdatePending] = useState(false)
  const refreshRequestSequence = useRef(0)
  const addTriggerRef = useRef<HTMLButtonElement | null>(null)
  const savingChainRef = useRef(false)
  const refreshQueuedDuringSave = useRef(false)
  const hasModelsRef = useRef(false)
  const modelUpdateInFlight = useRef(0)
  const modelReconcileInFlight = useRef(false)
  const modelReconcileSequence = useRef(0)
  const pendingReferenceRenames = useRef<ModelReferenceRename[]>([])
  const pendingModelUpdates = useRef<
    {
      index: number
      from: string
      stableAliases: { index: number; modelName: string }[]
    }[]
  >([])
  const providerMap = getProviderCatalogMap(providerOptions)
  const openAddSheet = (event: MouseEvent<HTMLButtonElement>) => {
    addTriggerRef.current = event.currentTarget
    setAddOpen(true)
  }
  const chainDirty =
    defaultModelDraft !== defaultModelBaseline ||
    JSON.stringify(fallbackChainDraft) !== JSON.stringify(fallbackChainBaseline)
  const latestEditorState = useRef({
    defaultModelDraft,
    defaultModelBaseline,
    fallbackChainDraft,
    fallbackChainBaseline,
    models,
    providerOptions,
    defaultProvider,
    chainDirty,
  })
  useLayoutEffect(() => {
    hasModelsRef.current = models.length > 0
    latestEditorState.current = {
      defaultModelDraft,
      defaultModelBaseline,
      fallbackChainDraft,
      fallbackChainBaseline,
      models,
      providerOptions,
      defaultProvider,
      chainDirty,
    }
  }, [
    chainDirty,
    defaultModelBaseline,
    defaultModelDraft,
    fallbackChainBaseline,
    fallbackChainDraft,
    models,
    providerOptions,
    defaultProvider,
  ])

  const fetchModels = useCallback(async () => {
    if (savingChainRef.current || modelReconcileInFlight.current) {
      return
    }
    const requestSequence = ++refreshRequestSequence.current
    setLoading((current) => !hasModelsRef.current || current)
    try {
      const data = await getModels()
      if (requestSequence !== refreshRequestSequence.current) return
      const persisted = {
        defaultModelName: data.default_model || "",
        fallbackChain: data.fallback_chain || [],
      }
      const latest = latestEditorState.current
      const renameCount = pendingReferenceRenames.current.length
      const modelUpdateCount = pendingModelUpdates.current.length
      const referenceRenames = [
        ...pendingReferenceRenames.current.slice(0, renameCount),
        ...deriveModelUpdateRenames(
          pendingModelUpdates.current.slice(0, modelUpdateCount),
          data.models,
        ),
      ]
      const rebased = latest.chainDirty
        ? rebaseDefaultChainDraft(
            {
              defaultModelName: latest.defaultModelBaseline,
              fallbackChain: latest.fallbackChainBaseline,
            },
            {
              defaultModelName: latest.defaultModelDraft,
              fallbackChain: latest.fallbackChainDraft,
            },
            persisted,
            latest.models,
            data.models,
            referenceRenames,
            data.provider_options || [],
            data.default_provider || "openai",
          )
        : persisted
      pendingReferenceRenames.current.splice(0, renameCount)
      pendingModelUpdates.current.splice(0, modelUpdateCount)
      setModels(sortModelList(data.models, rebased.defaultModelName))
      setProviderOptions(data.provider_options || [])
      setDefaultProvider(data.default_provider || "openai")
      setDefaultModelDraft(rebased.defaultModelName)
      setDefaultModelBaseline(persisted.defaultModelName)
      setFallbackChainDraft(rebased.fallbackChain)
      setFallbackChainBaseline(persisted.fallbackChain)
      setFetchError("")
    } catch (e) {
      if (requestSequence !== refreshRequestSequence.current) return
      setFetchError(e instanceof Error ? e.message : t("models.loadError"))
    } finally {
      if (requestSequence === refreshRequestSequence.current) {
        setLoading(false)
      }
    }
  }, [t])

  useEffect(() => {
    fetchModels()
  }, [fetchModels])

  const refreshAfterModelChange = useCallback(async () => {
    if (savingChainRef.current || modelUpdateInFlight.current > 0) {
      refreshQueuedDuringSave.current = true
      return
    }
    const requestSequence = ++refreshRequestSequence.current
    setRefreshing(true)
    try {
      const data = await getModels()
      if (requestSequence !== refreshRequestSequence.current) return
      const persisted = {
        defaultModelName: data.default_model || "",
        fallbackChain: data.fallback_chain || [],
      }
      const latest = latestEditorState.current
      const renameCount = pendingReferenceRenames.current.length
      const modelUpdateCount = pendingModelUpdates.current.length
      const referenceRenames = [
        ...pendingReferenceRenames.current.slice(0, renameCount),
        ...deriveModelUpdateRenames(
          pendingModelUpdates.current.slice(0, modelUpdateCount),
          data.models,
        ),
      ]
      const rebased = latest.chainDirty
        ? rebaseDefaultChainDraft(
            {
              defaultModelName: latest.defaultModelBaseline,
              fallbackChain: latest.fallbackChainBaseline,
            },
            {
              defaultModelName: latest.defaultModelDraft,
              fallbackChain: latest.fallbackChainDraft,
            },
            persisted,
            latest.models,
            data.models,
            referenceRenames,
            data.provider_options || [],
            data.default_provider || "openai",
          )
        : persisted
      pendingReferenceRenames.current.splice(0, renameCount)
      pendingModelUpdates.current.splice(0, modelUpdateCount)
      setModels(sortModelList(data.models, rebased.defaultModelName))
      setProviderOptions(data.provider_options || [])
      setDefaultProvider(data.default_provider || "openai")
      setDefaultModelDraft(rebased.defaultModelName)
      setDefaultModelBaseline(persisted.defaultModelName)
      setFallbackChainDraft(rebased.fallbackChain)
      setFallbackChainBaseline(persisted.fallbackChain)
      setFetchError("")
    } catch (e) {
      if (requestSequence !== refreshRequestSequence.current) return
      setFetchError(e instanceof Error ? e.message : t("models.loadError"))
    } finally {
      if (requestSequence === refreshRequestSequence.current) {
        setRefreshing(false)
      }
    }
  }, [t])

  const beginModelMutation = useCallback(() => {
    modelUpdateInFlight.current += 1
    ++modelReconcileSequence.current
    setModelUpdatePending(true)
    refreshQueuedDuringSave.current = true
    ++refreshRequestSequence.current
  }, [])

  const finishModelMutation = useCallback(() => {
    modelUpdateInFlight.current = Math.max(0, modelUpdateInFlight.current - 1)
    if (modelUpdateInFlight.current !== 0) return
    refreshQueuedDuringSave.current = false
    modelReconcileInFlight.current = true
    ++modelReconcileSequence.current
    const reconcileSequence = modelReconcileSequence.current
    const refreshPromise = refreshAfterModelChange()
    void refreshPromise.finally(() => {
      if (reconcileSequence === modelReconcileSequence.current) {
        modelReconcileInFlight.current = false
        setModelUpdatePending(false)
      }
    })
  }, [refreshAfterModelChange])

  useEffect(() => {
    if (savingChain || !refreshQueuedDuringSave.current) return
    refreshQueuedDuringSave.current = false
    void refreshAfterModelChange()
  }, [refreshAfterModelChange, savingChain])

  const handleSetDefault = (model: ModelInfo) => {
    if (
      !model.available ||
      !modelNameAllowedInDefaultChain(model.model_name, models)
    ) {
      return
    }
    if (defaultModelDraft === model.model_name) return
    setDefaultModelDraft(model.model_name)
    setModels((prev) => sortModelList(prev, model.model_name))
    const defaultIdentity = modelReferenceIdentity(
      model.model_name,
      models,
      providerOptions,
      defaultProvider,
    )
    setFallbackChainDraft((prev) =>
      prev.filter(
        (item) =>
          item !== model.model_name &&
          modelReferenceIdentity(
            item,
            models,
            providerOptions,
            defaultProvider,
          ) !== defaultIdentity,
      ),
    )
  }

  const handleToggleFallback = (model: ModelInfo) => {
    const defaultIdentity = modelReferenceIdentity(
      defaultModelDraft,
      models,
      providerOptions,
      defaultProvider,
    )
    if (
      model.model_name === defaultModelDraft ||
      modelReferenceIdentity(
        model.model_name,
        models,
        providerOptions,
        defaultProvider,
      ) === defaultIdentity ||
      !model.available ||
      !modelNameAllowedInDefaultChain(model.model_name, models)
    ) {
      return
    }
    setFallbackChainDraft((prev) =>
      prev.includes(model.model_name)
        ? prev.filter((item) => item !== model.model_name)
        : prev.some(
              (item) =>
                modelReferenceIdentity(
                  item,
                  models,
                  providerOptions,
                  defaultProvider,
                ) ===
                modelReferenceIdentity(
                  model.model_name,
                  models,
                  providerOptions,
                  defaultProvider,
                ),
            )
          ? prev
          : [...prev, model.model_name],
    )
  }

  const moveFallback = (modelName: string, targetIndex: number) => {
    setFallbackChainDraft((prev) => {
      const currentIndex = prev.indexOf(modelName)
      if (currentIndex === -1) {
        return prev
      }

      const next = [...prev]
      next.splice(currentIndex, 1)
      next.splice(targetIndex, 0, modelName)
      return next
    })
  }

  const handleSaveChain = async () => {
    if (modelUpdateInFlight.current > 0) {
      return
    }
    // Invalidate refreshes that captured the pre-save chain; the saved draft is
    // reconciled in place once the request settles.
    savingChainRef.current = true
    refreshQueuedDuringSave.current = true
    ++refreshRequestSequence.current
    const submitted = {
      defaultModelName: defaultModelDraft,
      fallbackChain: fallbackChainDraft,
    }
    setSavingChain(true)
    try {
      const saved = await updateDefaultChain({
        default_model: submitted.defaultModelName,
        fallback_chain: submitted.fallbackChain,
      })
      const persisted = {
        defaultModelName: saved.default_model || "",
        fallbackChain: saved.fallback_chain || [],
      }
      const latest = latestEditorState.current
      const rebased = rebaseDefaultChainDraft(
        submitted,
        {
          defaultModelName: latest.defaultModelDraft,
          fallbackChain: latest.fallbackChainDraft,
        },
        persisted,
        latest.models,
        latest.models,
        [],
        latest.providerOptions,
        latest.defaultProvider,
      )
      setModels((current) => sortModelList(current, rebased.defaultModelName))
      setDefaultModelBaseline(persisted.defaultModelName)
      setDefaultModelDraft(rebased.defaultModelName)
      setFallbackChainBaseline(persisted.fallbackChain)
      setFallbackChainDraft(rebased.fallbackChain)
      const gateway = await refreshGatewayState({ force: true })
      showSaveSuccessOrRestartToast(
        t,
        t("models.defaultChain.saveSuccess"),
        submitted.defaultModelName || t("navigation.models"),
        gateway?.restartRequired === true,
      )
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t("models.loadError"))
    } finally {
      savingChainRef.current = false
      setSavingChain(false)
    }
  }

  const handleResetChain = () => {
    setDefaultModelDraft(defaultModelBaseline)
    setModels((prev) => sortModelList(prev, defaultModelBaseline))
    setFallbackChainDraft(fallbackChainBaseline)
  }

  const providerGroups = groupModelsByProvider(
    models,
    defaultModelDraft,
    providerOptions,
    providerMap,
  )
  const {
    defaultModelEntryCount,
    fallbackDefaultConflictModelNames,
    defaultModelLabel,
    defaultChainAllowedModelNames,
  } = deriveDefaultChainState({
    models,
    defaultProvider,
    providerOptions,
    defaultModelDraft,
    fallbackChainDraft,
  })

  return {
    t,
    setup,
    models,
    setModels,
    providerOptions,
    setProviderOptions,
    defaultProvider,
    setDefaultProvider,
    loading,
    setLoading,
    refreshing,
    setRefreshing,
    fetchError,
    setFetchError,
    editingModel,
    setEditingModel,
    deletingModel,
    setDeletingModel,
    addOpen,
    setAddOpen,
    catalogOpen,
    setCatalogOpen,
    defaultChainOpen,
    setDefaultChainOpen,
    defaultModelDraft,
    setDefaultModelDraft,
    defaultModelBaseline,
    setDefaultModelBaseline,
    fallbackChainDraft,
    setFallbackChainDraft,
    fallbackChainBaseline,
    setFallbackChainBaseline,
    savingChain,
    setSavingChain,
    modelUpdatePending,
    setModelUpdatePending,
    refreshRequestSequence,
    addTriggerRef,
    savingChainRef,
    refreshQueuedDuringSave,
    hasModelsRef,
    modelUpdateInFlight,
    modelReconcileInFlight,
    modelReconcileSequence,
    pendingReferenceRenames,
    pendingModelUpdates,
    providerMap,
    openAddSheet,
    chainDirty,
    latestEditorState,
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
    defaultModelEntryCount,
    fallbackDefaultConflictModelNames,
    defaultModelLabel,
    defaultChainAllowedModelNames,
  }
}
