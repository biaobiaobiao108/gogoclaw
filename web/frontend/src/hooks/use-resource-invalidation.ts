import { useEffect } from "react"

export const RESOURCE_INVALIDATION_EVENT = "gogoclaw:resource-invalidation"

export interface ResourceInvalidation {
  resource: "session" | "work" | "inbox" | "bot"
  resource_id?: string
}

export function useResourceInvalidation(
  listener: (resources: ResourceInvalidation[]) => void,
) {
  useEffect(() => {
    const handle = (event: Event) => {
      const detail = (event as CustomEvent<ResourceInvalidation[]>).detail
      listener(detail ?? [])
    }
    window.addEventListener(RESOURCE_INVALIDATION_EVENT, handle)
    return () => window.removeEventListener(RESOURCE_INVALIDATION_EVENT, handle)
  }, [listener])
}

export function useGlobalResourceInvalidation() {
  useEffect(() => {
    const source = new EventSource("/api/changes/stream")
    const handle = (event: MessageEvent) => {
      try {
        const payload = JSON.parse(event.data) as {
          resources?: ResourceInvalidation[]
        }
        window.dispatchEvent(
          new CustomEvent(RESOURCE_INVALIDATION_EVENT, {
            detail: payload.resources ?? [],
          }),
        )
      } catch {
        // A malformed invalidation is ignored; EventSource reconnects with its
        // cursor and the next valid frame triggers a fresh read.
      }
    }
    source.addEventListener("invalidate", handle as EventListener)
    return () => source.close()
  }, [])
}
