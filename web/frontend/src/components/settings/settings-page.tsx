import { IconBook, IconLogout } from "@tabler/icons-react"
import { useTranslation } from "react-i18next"

import { postLauncherDashboardLogout } from "@/api/launcher-auth"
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
  AlertDialogTrigger,
} from "@/components/ui/alert-dialog"
import { Button } from "@/components/ui/button"
import { SegmentedControl } from "@/components/ui/segmented-control"
import { type Theme, useTheme } from "@/hooks/use-theme"

const DOCS_URL = "https://github.com/biaobiaobiao108/gogoclaw/tree/main/docs"

function SettingsSection({
  title,
  children,
}: {
  title: string
  children: React.ReactNode
}) {
  return (
    <section className="border-border grid gap-4 border-t py-6 first:border-t-0 first:pt-0 md:grid-cols-[200px_minmax(0,448px)] md:gap-6">
      <h2 className="text-[15px] leading-[22px] font-semibold">{title}</h2>
      <div>{children}</div>
    </section>
  )
}

export function SettingsPage() {
  const { t, i18n } = useTranslation()
  const { theme, setTheme } = useTheme()
  const language = i18n.resolvedLanguage?.startsWith("zh") ? "zh" : "en"

  const logout = async () => {
    await postLauncherDashboardLogout()
    globalThis.location.assign("/launcher-login")
  }

  return (
    <div className="flex h-full min-h-0 flex-col">
      <PageHeader title={t("navigation.settings")} />
      <div className="min-h-0 flex-1 overflow-auto px-4 py-6 sm:px-6 lg:px-8">
        <div className="mx-auto w-full max-w-4xl">
          <SettingsSection title={t("settings.appearance")}>
            <div className="flex min-h-11 items-center justify-between gap-4">
              <span className="text-sm">{t("settings.theme")}</span>
              <SegmentedControl<Theme>
                value={theme}
                onChange={(value) => setTheme(value)}
                ariaLabel={t("settings.theme")}
                options={[
                  { value: "light", label: t("settings.themeLight") },
                  { value: "dark", label: t("settings.themeDark") },
                ]}
              />
            </div>
          </SettingsSection>

          <SettingsSection title={t("settings.language")}>
            <div className="flex min-h-11 items-center justify-between gap-4">
              <span className="text-sm">{t("settings.languageLabel")}</span>
              <SegmentedControl
                value={language}
                onChange={(value) => void i18n.changeLanguage(value)}
                ariaLabel={t("settings.languageLabel")}
                options={[
                  { value: "zh", label: "简体中文" },
                  { value: "en", label: "English" },
                ]}
              />
            </div>
          </SettingsSection>

          <SettingsSection title={t("settings.documentation")}>
            <div className="flex min-h-11 items-center">
              <Button asChild variant="outline" size="sm">
                <a href={DOCS_URL} target="_blank" rel="noreferrer">
                  <IconBook className="size-4" aria-hidden="true" />
                  {t("settings.openDocs")}
                </a>
              </Button>
            </div>
          </SettingsSection>

          <SettingsSection title={t("settings.account")}>
            <div className="flex flex-wrap items-center justify-between gap-4">
              <p className="text-muted-foreground max-w-sm text-sm leading-5">
                {t("settings.accountHint")}
              </p>
              <AlertDialog>
                <AlertDialogTrigger asChild>
                  <Button variant="outline" size="sm">
                    <IconLogout className="size-4" aria-hidden="true" />
                    {t("header.logout.tooltip")}
                  </Button>
                </AlertDialogTrigger>
                <AlertDialogContent>
                  <AlertDialogHeader>
                    <AlertDialogTitle>
                      {t("header.logout.tooltip")}
                    </AlertDialogTitle>
                    <AlertDialogDescription>
                      {t("header.logout.description")}
                    </AlertDialogDescription>
                  </AlertDialogHeader>
                  <AlertDialogFooter>
                    <AlertDialogCancel>{t("common.cancel")}</AlertDialogCancel>
                    <AlertDialogAction
                      className="bg-destructive text-destructive-foreground hover:bg-destructive/90"
                      onClick={() => void logout()}
                    >
                      {t("header.logout.confirm")}
                    </AlertDialogAction>
                  </AlertDialogFooter>
                </AlertDialogContent>
              </AlertDialog>
            </div>
          </SettingsSection>
        </div>
      </div>
    </div>
  )
}
