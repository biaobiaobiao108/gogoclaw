import { type PropsWithChildren, useEffect } from "react"

import { AppLayout } from "@/components/app-layout"
import { initializeChatStore } from "@/features/chat/controller"
import { useGlobalResourceInvalidation } from "@/hooks/use-resource-invalidation"

export default function AuthenticatedLayout({ children }: PropsWithChildren) {
  useGlobalResourceInvalidation()
  useEffect(() => {
    initializeChatStore()
  }, [])

  return <AppLayout>{children}</AppLayout>
}
