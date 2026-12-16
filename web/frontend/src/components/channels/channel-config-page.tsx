import { IconArrowLeft, IconLoader2 } from "@tabler/icons-react"
import { Link, useNavigate } from "@tanstack/react-router"
import { useCallback, useEffect, useMemo, useRef, useState } from "react"
import { useTranslation } from "react-i18next"

import {
  type ChannelConfig,
  getChannelConfig,
  getChannelsCatalog,
  patchAppConfig,
  type SupportedChannel,
} from "@/api/channels"
import { type ArrayFieldFlusher } from "@/components/channels/channel-array-list-field"
import {
  normalizeAllowFromValues,
  serializeStringArrayForSubmit,
} from "@/components/channels/channel-array-utils"
import {
  buildEditConfig,
  getFieldValueForValidation,
  isSecretField,
  SECRET_FIELD_MAP,
} from "@/components/channels/channel-config-fields"
import { getChannelDisplayName } from "@/components/channels/channel-display-name"
import { DiscordForm } from "@/components/channels/channel-forms/discord-form"
import { FeishuForm } from "@/components/channels/channel-forms/feishu-form"
import { GenericForm } from "@/components/channels/channel-forms/generic-form"
import { TelegramForm } from "@/components/channels/channel-forms/telegram-form"
import { WeixinForm } from "@/components/channels/channel-forms/weixin-form"
import { PageHeader } from "@/components/page-header"
import { Button } from "@/components/ui/button"
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import { StickyActionBar } from "@/components/ui/sticky-action-bar"
import { Switch } from "@/components/ui/switch"
import { useChannelCatalog } from "@/hooks/use-channel-catalog"
import { useGateway } from "@/hooks/use-gateway"
import { showSaveSuccessOrRestartToast } from "@/lib/restart-required"
import { refreshGatewayState } from "@/store/gateway"

interface ChannelConfigPageProps {
  channelName: string
}

function asRecord(value: unknown): Record<string, unknown> {
  if (value && typeof value === "object" && !Array.isArray(value)) {
    return value as Record<string, unknown>
  }
  return {}
}

function asString(value: unknown): string {
  return typeof value === "string" ? value : ""
}

function asBool(value: unknown): boolean {
  return value === true
}

function setRecordValueByPath(
  source: Record<string, unknown>,
  pathSegments: string[],
  value: unknown,
): Record<string, unknown> {
  const [segment, ...rest] = pathSegments
  if (!segment) {
    return source
  }
  if (rest.length === 0) {
    return { ...source, [segment]: value }
  }
  return {
    ...source,
    [segment]: setRecordValueByPath(asRecord(source[segment]), rest, value),
  }
}

function setConfigValueByPath(
  source: ChannelConfig,
  fieldPath: string,
  value: unknown,
): ChannelConfig {
  return setRecordValueByPath(source, fieldPath.split("."), value)
}

function serializeGroupTriggerForSubmit(value: unknown): unknown {
  const groupTrigger = asRecord(value)
  if (Object.keys(groupTrigger).length === 0) {
    return value
  }
  return {
    ...groupTrigger,
    prefixes: serializeStringArrayForSubmit(groupTrigger.prefixes),
  }
}

const CHANNEL_COMMON_CONFIG_KEYS = new Set([
  "allow_from",
  "group_trigger",
  "placeholder",
  "reasoning_channel_id",
  "typing",
])

function normalizeConfig(
  _channel: SupportedChannel,
  rawConfig: ChannelConfig,
): ChannelConfig {
  return { ...rawConfig }
}

function buildSavePayload(
  channel: SupportedChannel,
  editConfig: ChannelConfig,
  enabled: boolean,
): ChannelConfig {
  const payload: ChannelConfig = { enabled, type: channel.config_key }
  const settings: ChannelConfig = {}

  for (const [key, value] of Object.entries(editConfig)) {
    if (key.startsWith("_")) continue
    if (key === "enabled") continue
    if (CHANNEL_COMMON_CONFIG_KEYS.has(key)) {
      if (key === "allow_from") {
        payload[key] = serializeStringArrayForSubmit(
          normalizeAllowFromValues(value),
        )
      } else if (key === "group_trigger") {
        payload[key] = serializeGroupTriggerForSubmit(value)
      } else {
        payload[key] = value
      }
      continue
    }
    if (isSecretField(key)) continue

    settings[key] = serializeStringArrayForSubmit(value)
  }

  for (const [secretKey, editKey] of Object.entries(SECRET_FIELD_MAP)) {
    const incoming = asString(editConfig[editKey])
    if (incoming !== "") {
      settings[secretKey] = incoming
      continue
    }
    const existing = asString(editConfig[secretKey]).trim()
    if (existing !== "") {
      settings[secretKey] = existing
    }
  }

  if (Object.keys(settings).length > 0) {
    payload.settings = settings
  }

  return payload
}

function isConfigured(
  channel: SupportedChannel,
  config: ChannelConfig,
  configuredSecrets: readonly string[],
): boolean {
  const hasValue = (key: string) =>
    !isMissingRequiredValue(
      getFieldValueForValidation(config, configuredSecrets, key),
    )

  switch (channel.name) {
    case "telegram":
      return hasValue("token")
    case "discord":
      return hasValue("token")
    case "feishu":
      return hasValue("app_id") && hasValue("app_secret")
    case "qq":
      return hasValue("app_id") && hasValue("app_secret")
    case "weixin":
      return hasValue("account_id")
    case "pico":
      return hasValue("token")
    default:
      return false
  }
}

function getRequiredFieldKeys(channelName: string): string[] {
  switch (channelName) {
    case "telegram":
      return ["token"]
    case "discord":
      return ["token"]
    case "feishu":
      return ["app_id", "app_secret"]
    case "qq":
      return ["app_id", "app_secret"]
    case "pico":
      return ["token"]
    default:
      return []
  }
}

function isMissingRequiredValue(value: unknown): boolean {
  if (value === null || value === undefined) {
    return true
  }
  if (typeof value === "string") {
    return value.trim() === ""
  }
  if (Array.isArray(value)) {
    return value.length === 0
  }
  return false
}

function getChannelDocSlug(channelName: string): string {
  return channelName.replaceAll("_", "-")
}

const CHANNELS_WITHOUT_DOCS = new Set(["pico"])

export function ChannelConfigPage({ channelName }: ChannelConfigPageProps) {
  const { t, i18n } = useTranslation()
  const navigate = useNavigate()
  const { channels: catalogChannels } = useChannelCatalog()
  const { state: gatewayState } = useGateway()

  const [loading, setLoading] = useState(true)
  const [saving, setSaving] = useState(false)
  const [fetchError, setFetchError] = useState("")
  const [serverError, setServerError] = useState("")
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({})

  const [channel, setChannel] = useState<SupportedChannel | null>(null)
  const [baseConfig, setBaseConfig] = useState<ChannelConfig>({})
  const [editConfig, setEditConfig] = useState<ChannelConfig>({})
  const [configuredSecrets, setConfiguredSecrets] = useState<string[]>([])
  const [enabled, setEnabled] = useState(false)
  const [arrayFieldResetVersion, setArrayFieldResetVersion] = useState(0)
  const arrayFieldFlushersRef = useRef(new Map<string, ArrayFieldFlusher>())
  const loadRequestIdRef = useRef(0)

  const resetPageState = useCallback(() => {
    arrayFieldFlushersRef.current.clear()
    setChannel(null)
    setBaseConfig({})
    setEditConfig({})
    setConfiguredSecrets([])
    setEnabled(false)
    setFetchError("")
    setServerError("")
    setFieldErrors({})
    setArrayFieldResetVersion((version) => version + 1)
  }, [])

  const loadData = useCallback(
    async (silent = false) => {
      const requestId = loadRequestIdRef.current + 1
      loadRequestIdRef.current = requestId
      if (!silent) setLoading(true)
      try {
        const catalog = await getChannelsCatalog()
        if (loadRequestIdRef.current !== requestId) return
        const matched =
          catalog.channels.find((item) => item.name === channelName) ?? null

        if (!matched) {
          resetPageState()
          setFetchError(
            t("channels.page.notFound", {
              name: channelName,
            }),
          )
          return
        }

        const channelConfig = await getChannelConfig(channelName)
        if (loadRequestIdRef.current !== requestId) return
        const raw = asRecord(channelConfig.config)
        const normalized = normalizeConfig(matched, raw)

        setChannel(matched)
        setBaseConfig(normalized)
        setEditConfig(buildEditConfig(matched.name, normalized))
        setConfiguredSecrets(channelConfig.configured_secrets ?? [])
        setEnabled(asBool(normalized.enabled))
        setFetchError("")
        setServerError("")
        setFieldErrors({})
      } catch (e) {
        if (loadRequestIdRef.current !== requestId) return
        setConfiguredSecrets([])
        setFetchError(e instanceof Error ? e.message : t("channels.loadError"))
      } finally {
        if (!silent && loadRequestIdRef.current === requestId) {
          setLoading(false)
        }
      }
    },
    [channelName, resetPageState, t],
  )

  useEffect(() => {
    resetPageState()
    setLoading(true)
    loadData()
  }, [loadData, resetPageState])

  const previousGatewayStatusRef = useRef(gatewayState)
  useEffect(() => {
    const previousStatus = previousGatewayStatusRef.current
    if (previousStatus !== "running" && gatewayState === "running") {
      void loadData()
    }
    previousGatewayStatusRef.current = gatewayState
  }, [gatewayState, loadData])

  const configured = useMemo(() => {
    if (!channel) return false
    return isConfigured(channel, editConfig, configuredSecrets)
  }, [channel, configuredSecrets, editConfig])

  const isDirty = useMemo(() => {
    if (loading || !channel || channel.name !== channelName) return false
    const basePayload = buildSavePayload(
      channel,
      buildEditConfig(channel.name, baseConfig),
      asBool(baseConfig.enabled),
    )
    const currentPayload = buildSavePayload(channel, editConfig, enabled)
    return JSON.stringify(basePayload) !== JSON.stringify(currentPayload)
  }, [baseConfig, channel, channelName, editConfig, enabled, loading])

  const docsUrl = useMemo(() => {
    if (!channel) return ""
    if (CHANNELS_WITHOUT_DOCS.has(channel.name)) return ""
    const language = (
      i18n.resolvedLanguage ??
      i18n.language ??
      ""
    ).toLowerCase()
    const slug = getChannelDocSlug(channel.name)
    const file = language.startsWith("zh") ? "README.zh.md" : "README.md"
    return `https://github.com/biaobiaobiao108/gogoclaw/blob/main/docs/channels/${slug}/${file}`
  }, [channel, i18n.language, i18n.resolvedLanguage])

  const channelDisplayName = useMemo(() => {
    if (!channel) return channelName
    return getChannelDisplayName(channel, t)
  }, [channel, channelName, t])

  const hiddenKeys = useMemo(() => [], [])
  const requiredKeys = useMemo(
    () => getRequiredFieldKeys(channelName),
    [channelName],
  )

  const handleChange = useCallback((key: string, value: unknown) => {
    const normalizedKey = key.startsWith("_") ? key.slice(1) : key
    setEditConfig((prev) => ({ ...prev, [key]: value }))
    setFieldErrors((prev) => {
      if (!(key in prev) && !(normalizedKey in prev)) {
        return prev
      }
      const next = { ...prev }
      delete next[key]
      delete next[normalizedKey]
      return next
    })
  }, [])

  const registerArrayFieldFlusher = useCallback(
    (fieldPath: string, flusher: ArrayFieldFlusher | null) => {
      if (flusher) {
        arrayFieldFlushersRef.current.set(fieldPath, flusher)
        return
      }
      arrayFieldFlushersRef.current.delete(fieldPath)
    },
    [],
  )

  const flushPendingArrayFieldDrafts = useCallback(
    (sourceConfig: ChannelConfig): ChannelConfig => {
      let nextConfig = sourceConfig
      for (const [fieldPath, flusher] of arrayFieldFlushersRef.current) {
        const flushedValue = flusher()
        if (flushedValue === null) {
          continue
        }
        nextConfig = setConfigValueByPath(nextConfig, fieldPath, flushedValue)
      }
      return nextConfig
    },
    [],
  )

  const handleReset = () => {
    if (!channel) return
    setEditConfig(buildEditConfig(channel.name, baseConfig))
    setEnabled(asBool(baseConfig.enabled))
    setServerError("")
    setFieldErrors({})
    setArrayFieldResetVersion((version) => version + 1)
  }

  const handleSave = async () => {
    if (!channel) return

    const preparedEditConfig = flushPendingArrayFieldDrafts(editConfig)
    if (preparedEditConfig !== editConfig) {
      setEditConfig(preparedEditConfig)
    }

    const missingRequiredFields = requiredKeys.filter((key) =>
      isMissingRequiredValue(
        getFieldValueForValidation(preparedEditConfig, configuredSecrets, key),
      ),
    )
    if (missingRequiredFields.length > 0) {
      const requiredFieldError = t("channels.validation.requiredField")
      const nextFieldErrors: Record<string, string> = {}
      for (const key of missingRequiredFields) {
        nextFieldErrors[key] = requiredFieldError
      }
      setFieldErrors(nextFieldErrors)
      setServerError("")
      return
    }

    setSaving(true)
    setServerError("")
    setFieldErrors({})
    try {
      const savePayload = buildSavePayload(channel, preparedEditConfig, enabled)
      await patchAppConfig({
        channel_list: {
          [channel.config_key]: savePayload,
        },
      })
      await loadData()
      const gateway = await refreshGatewayState({ force: true })
      showSaveSuccessOrRestartToast(
        t,
        t("channels.page.saveSuccess"),
        channelDisplayName,
        gateway?.restartRequired === true,
      )
    } catch (e) {
      const message =
        e instanceof Error ? e.message : t("channels.page.saveError")
      setServerError(message)
    } finally {
      setSaving(false)
    }
  }

  const handleWeixinBindSuccess = useCallback(async () => {
    try {
      setEnabled(true)
      await Promise.all([loadData(true), refreshGatewayState({ force: true })])
    } catch (e) {
      const message =
        e instanceof Error ? e.message : t("channels.page.saveError")
      setServerError(message)
      await loadData(true)
    }
  }, [loadData, t])

  const renderForm = () => {
    if (!channel) return null
    const isEdit = configured

    switch (channel.name) {
      case "telegram":
        return (
          <TelegramForm
            config={editConfig}
            onChange={handleChange}
            configuredSecrets={configuredSecrets}
            fieldErrors={fieldErrors}
            registerArrayFieldFlusher={registerArrayFieldFlusher}
            arrayFieldResetVersion={arrayFieldResetVersion}
          />
        )
      case "discord":
        return (
          <DiscordForm
            config={editConfig}
            onChange={handleChange}
            configuredSecrets={configuredSecrets}
            fieldErrors={fieldErrors}
            registerArrayFieldFlusher={registerArrayFieldFlusher}
            arrayFieldResetVersion={arrayFieldResetVersion}
          />
        )
      case "feishu":
        return (
          <FeishuForm
            config={editConfig}
            onChange={handleChange}
            configuredSecrets={configuredSecrets}
            fieldErrors={fieldErrors}
            registerArrayFieldFlusher={registerArrayFieldFlusher}
            arrayFieldResetVersion={arrayFieldResetVersion}
          />
        )
      case "weixin":
        return (
          <WeixinForm
            config={editConfig}
            onChange={handleChange}
            isEdit={isEdit}
            onBindSuccess={() => void handleWeixinBindSuccess()}
            registerArrayFieldFlusher={registerArrayFieldFlusher}
            arrayFieldResetVersion={arrayFieldResetVersion}
          />
        )
      default:
        return (
          <GenericForm
            config={editConfig}
            onChange={handleChange}
            configuredSecrets={configuredSecrets}
            hiddenKeys={hiddenKeys}
            requiredKeys={requiredKeys}
            supportsStreaming={channel?.name === "pico"}
            fieldErrors={fieldErrors}
            registerArrayFieldFlusher={registerArrayFieldFlusher}
            arrayFieldResetVersion={arrayFieldResetVersion}
          />
        )
    }
  }

  return (
    <div className="channel-route-enter flex h-full flex-col">
      <PageHeader
        title={channelDisplayName}
        leading={
          <Button
            asChild
            variant="ghost"
            size="icon"
            className="text-muted-foreground hover:text-foreground"
          >
            <Link
              to="/channels"
              aria-label={t("channels.page.backToList")}
              title={t("channels.page.backToList")}
            >
              <IconArrowLeft className="size-4" aria-hidden="true" />
            </Link>
          </Button>
        }
        titleExtra={
          channel &&
          docsUrl && (
            <a
              href={docsUrl}
              target="_blank"
              rel="noreferrer"
              className="text-muted-foreground hover:text-foreground text-xs underline underline-offset-2"
            >
              {t("channels.page.docLink")}
            </a>
          )
        }
      >
        {catalogChannels.length > 0 && (
          <Select
            value={channelName}
            onValueChange={(name) => {
              void navigate({
                to: "/channels/$name",
                params: { name },
              })
            }}
          >
            <SelectTrigger
              size="sm"
              className="w-40"
              aria-label={t("channels.page.switchChannel")}
            >
              <SelectValue />
            </SelectTrigger>
            <SelectContent align="end">
              {catalogChannels.map((catalogChannel) => (
                <SelectItem
                  key={catalogChannel.name}
                  value={catalogChannel.name}
                >
                  {getChannelDisplayName(catalogChannel, t)}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        )}
      </PageHeader>

      <div className="flex min-h-0 flex-1 justify-center overflow-y-auto px-4 pb-8 sm:px-6">
        {loading ? (
          <div className="flex items-center justify-center py-20">
            <IconLoader2 className="text-muted-foreground size-6 animate-spin" />
          </div>
        ) : fetchError ? (
          <div className="text-destructive bg-destructive/10 rounded-lg px-4 py-3 text-sm">
            {fetchError}
          </div>
        ) : (
          <div className="w-full max-w-4xl space-y-6 pt-5">
            <div className="border-border flex min-h-11 items-center justify-between gap-4 border-b pb-3">
              <p className="text-sm font-medium">
                {t("channels.page.enableLabel")}
              </p>
              <Switch
                checked={enabled}
                onCheckedChange={setEnabled}
                aria-label={t("channels.page.enableLabel")}
              />
            </div>

            {renderForm()}

            {serverError && (
              <p className="text-destructive text-sm">{serverError}</p>
            )}
          </div>
        )}
      </div>
      {isDirty && !loading && !fetchError && (
        <StickyActionBar>
          <p role="status" className="text-sm font-medium">
            {t("common.saveChangesTitle")}
          </p>
          <div className="flex items-center gap-2">
            <Button variant="outline" onClick={handleReset} disabled={saving}>
              {t("common.reset")}
            </Button>
            <Button onClick={handleSave} disabled={saving}>
              {saving ? t("common.saving") : t("common.save")}
            </Button>
          </div>
        </StickyActionBar>
      )}
    </div>
  )
}
