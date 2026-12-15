import { IconBook, IconLogout, IconMoon, IconSun } from "@tabler/icons-react"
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
import { useTheme } from "@/hooks/use-theme"

const DOCS_URL = "https://github.com/biaobiaobiao108/gogoclaw/tree/main/docs"

function Section({
  title,
  children,
}: {
  title: string
  children: React.ReactNode
}) {
  return (
    <section className="border-border grid gap-4 border-t py-6 first:border-t-0 first:pt-0 md:grid-cols-[220px_minmax(0,448px)] md:gap-6">
      <h2 className="text-[15px] leading-[22px] font-semibold">{title}</h2>
      <div>{children}</div>
    </section>
  )
}

function SettingRow({
  label,
  children,
}: {
  label: string
  children: React.ReactNode
}) {
  return (
    <div className="border-border/70 flex min-h-11 items-center justify-between gap-4 border-b last:border-b-0">
      <span className="text-sm">{label}</span>
      {children}
    </div>
  )
}

export function SettingsPage() {
  const { t, i18n } = useTranslation()
  const { theme, toggleTheme } = useTheme()

  const logout = async () => {
    await postLauncherDashboardLogout()
    globalThis.location.assign("/launcher-login")
  }

  return (
    <div className="flex h-full min-h-0 flex-col">
      <PageHeader title={t("navigation.general")} />
      <div className="min-h-0 flex-1 overflow-auto p-4 sm:p-6 lg:p-8">
        <div className="mx-auto w-full max-w-4xl">
          <Section title={t("navigation.general")}>
            <SettingRow
              label={
                theme === "dark"
                  ? t("header.theme.switchToLight")
                  : t("header.theme.switchToDark")
              }
            >
              <Button
                type="button"
                variant="outline"
                size="sm"
                onClick={toggleTheme}
              >
                {theme === "dark" ? (
                  <IconSun className="size-4" />
                ) : (
                  <IconMoon className="size-4" />
                )}
                {theme === "dark"
                  ? t("header.theme.light", "浅色")
                  : t("header.theme.dark", "深色")}
              </Button>
            </SettingRow>

            <SettingRow label={t("header.language")}>
              <div
                className="flex gap-1"
                role="group"
                aria-label={t("header.language")}
              >
                {[
                  ["zh", "简体中文"],
                  ["en", "English"],
                ].map(([language, label]) => (
                  <Button
                    key={language}
                    type="button"
                    size="sm"
                    variant={
                      i18n.resolvedLanguage === language ? "default" : "outline"
                    }
                    aria-pressed={i18n.resolvedLanguage === language}
                    onClick={() => void i18n.changeLanguage(language)}
                  >
                    {label}
                  </Button>
                ))}
              </div>
            </SettingRow>

            <SettingRow label={t("header.docs")}>
              <Button asChild variant="outline" size="sm">
                <a href={DOCS_URL} target="_blank" rel="noreferrer">
                  <IconBook className="size-4" />
                  {t("header.docs")}
                </a>
              </Button>
            </SettingRow>
          </Section>

          <Section title={t("header.logout.tooltip")}>
            <AlertDialog>
              <AlertDialogTrigger asChild>
                <Button variant="outline" size="sm">
                  <IconLogout className="size-4" />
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
                  <AlertDialogAction onClick={() => void logout()}>
                    {t("header.logout.confirm")}
                  </AlertDialogAction>
                </AlertDialogFooter>
              </AlertDialogContent>
            </AlertDialog>
          </Section>
        </div>
      </div>
    </div>
  )
}
