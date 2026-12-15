import {
  IconBook,
  IconLanguage,
  IconLogout,
  IconMoon,
  IconSun,
} from "@tabler/icons-react"
import { type ReactNode, useState } from "react"
import { useTranslation } from "react-i18next"
import { toast } from "sonner"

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

function SettingsRow({
  title,
  description,
  children,
}: {
  title: string
  description: string
  children: ReactNode
}) {
  return (
    <section className="grid gap-3 sm:grid-cols-[220px_minmax(0,1fr)] sm:gap-6">
      <div className="space-y-1">
        <h2 className="text-sm font-medium">{title}</h2>
        <p className="text-muted-foreground text-xs leading-relaxed">
          {description}
        </p>
      </div>
      <div className="flex min-w-0 flex-wrap items-center gap-2">
        {children}
      </div>
    </section>
  )
}

export function SettingsGeneralPage() {
  const { t, i18n } = useTranslation()
  const { theme, setTheme } = useTheme()
  const [logoutPending, setLogoutPending] = useState(false)
  const language = (i18n.resolvedLanguage ?? i18n.language ?? "")
    .toLowerCase()
    .startsWith("zh")
    ? "zh"
    : "en"

  const handleLogout = async () => {
    setLogoutPending(true)
    try {
      await postLauncherDashboardLogout()
      globalThis.location.assign("/launcher-login")
    } catch {
      toast.error(t("settings.general.logoutFailed"))
      setLogoutPending(false)
    }
  }

  return (
    <div className="flex h-full min-h-0 flex-col">
      <PageHeader title={t("settings.general.title")} />
      <div className="min-h-0 flex-1 overflow-y-auto px-4 py-6 sm:px-6">
        <div className="mx-auto w-full max-w-3xl space-y-8 pb-12">
          <SettingsRow
            title={t("settings.general.appearanceTitle")}
            description={t("settings.general.appearanceDescription")}
          >
            <div
              role="group"
              aria-label={t("settings.general.appearanceTitle")}
              className="flex flex-wrap gap-2"
            >
              <Button
                type="button"
                variant={theme === "light" ? "secondary" : "outline"}
                aria-pressed={theme === "light"}
                onClick={() => setTheme("light")}
              >
                <IconSun className="size-4" />
                {t("settings.general.themeLight")}
              </Button>
              <Button
                type="button"
                variant={theme === "dark" ? "secondary" : "outline"}
                aria-pressed={theme === "dark"}
                onClick={() => setTheme("dark")}
              >
                <IconMoon className="size-4" />
                {t("settings.general.themeDark")}
              </Button>
            </div>
          </SettingsRow>

          <SettingsRow
            title={t("settings.general.languageTitle")}
            description={t("settings.general.languageDescription")}
          >
            <div
              role="group"
              aria-label={t("settings.general.languageTitle")}
              className="flex flex-wrap gap-2"
            >
              <Button
                type="button"
                variant={language === "en" ? "secondary" : "outline"}
                aria-pressed={language === "en"}
                onClick={() => void i18n.changeLanguage("en")}
              >
                <IconLanguage className="size-4" />
                English
              </Button>
              <Button
                type="button"
                variant={language === "zh" ? "secondary" : "outline"}
                aria-pressed={language === "zh"}
                onClick={() => void i18n.changeLanguage("zh")}
              >
                <IconLanguage className="size-4" />
                简体中文
              </Button>
            </div>
          </SettingsRow>

          <SettingsRow
            title={t("settings.general.docsTitle")}
            description={t("settings.general.docsDescription")}
          >
            <Button variant="outline" asChild>
              <a href={DOCS_URL} target="_blank" rel="noreferrer">
                <IconBook className="size-4" />
                {t("settings.general.docsOpen")}
              </a>
            </Button>
          </SettingsRow>

          <SettingsRow
            title={t("settings.general.accountTitle")}
            description={t("settings.general.accountDescription")}
          >
            <AlertDialog>
              <AlertDialogTrigger asChild>
                <Button
                  type="button"
                  variant="outline"
                  className="text-destructive hover:text-destructive"
                  disabled={logoutPending}
                >
                  <IconLogout className="size-4" />
                  {t("settings.general.logout")}
                </Button>
              </AlertDialogTrigger>
              <AlertDialogContent>
                <AlertDialogHeader>
                  <AlertDialogTitle>
                    {t("settings.general.logoutConfirm")}
                  </AlertDialogTitle>
                  <AlertDialogDescription>
                    {t("settings.general.logoutDescription")}
                  </AlertDialogDescription>
                </AlertDialogHeader>
                <AlertDialogFooter>
                  <AlertDialogCancel>{t("common.cancel")}</AlertDialogCancel>
                  <AlertDialogAction
                    className="bg-destructive text-destructive-foreground hover:bg-destructive/90"
                    disabled={logoutPending}
                    onClick={(event) => {
                      event.preventDefault()
                      void handleLogout()
                    }}
                  >
                    {t("settings.general.logoutConfirm")}
                  </AlertDialogAction>
                </AlertDialogFooter>
              </AlertDialogContent>
            </AlertDialog>
          </SettingsRow>
        </div>
      </div>
    </div>
  )
}
