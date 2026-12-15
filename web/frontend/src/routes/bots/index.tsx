import { createFileRoute } from "@tanstack/react-router"

import { BotsPage } from "@/components/workbench/bots-page"

export const Route = createFileRoute("/bots/")({ component: BotsPage })
