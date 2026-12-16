import { IconRefresh, IconSearch, IconX } from "@tabler/icons-react"
import {
  type InfiniteData,
  useInfiniteQuery,
  useQueryClient,
} from "@tanstack/react-query"
import { useVirtualizer } from "@tanstack/react-virtual"
import { useCallback, useEffect, useMemo, useRef, useState } from "react"
import { useTranslation } from "react-i18next"

import {
  deleteManagedSession,
  getManagedSessions,
  type ManagedSession,
  type ManagedSessionPage,
  SessionRuntimeActiveError,
} from "@/api/session-management"
import { ChannelIcon } from "@/components/channels/channel-icons"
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
} from "@/components/ui/alert-dialog"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { EmptyState, ErrorState, ListSkeleton } from "@/components/ui/states"
import { useIsMobile } from "@/hooks/use-mobile"

import { ManagedTranscript } from "./managed-transcript"

export function SessionsPage() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const isMobile = useIsMobile()
  const [selected, setSelected] = useState<ManagedSession | null>(null)
  const [detailRefresh, setDetailRefresh] = useState(0)
  const [query, setQuery] = useState("")
  const [search, setSearch] = useState("")
  const [error, setError] = useState("")
  const [pending, setPending] = useState(false)
  const [confirm, setConfirm] = useState(false)
  const listRef = useRef<HTMLDivElement>(null)
  const waitingForSearch = query.trim() !== search

  useEffect(() => {
    const timer = setTimeout(() => setSearch(query.trim()), 250)
    return () => clearTimeout(timer)
  }, [query])

  const list = useInfiniteQuery({
    queryKey: ["managed-sessions", search],
    queryFn: ({ pageParam, signal }) =>
      getManagedSessions(search, pageParam, signal),
    initialPageParam: "",
    getNextPageParam: (page) => page.next_cursor,
    staleTime: Infinity,
    gcTime: 0,
    retry: false,
  })
  const pages = list.data?.pages
  const items = useMemo(() => {
    const unique = new Map<string, ManagedSession>()
    for (const page of pages ?? []) {
      for (const item of page.items) unique.set(item.id, item)
    }
    return [...unique.values()]
  }, [pages])

  useEffect(() => {
    if (isMobile || selected || items.length === 0) return
    setSelected(items[0])
  }, [isMobile, items, selected])

  const getItemKey = useCallback((index: number) => items[index].id, [items])
  const virtualizer = useVirtualizer({
    count: waitingForSearch ? 0 : items.length,
    getScrollElement: () => listRef.current,
    getItemKey,
    estimateSize: () => 84,
    overscan: 6,
  })

  const refresh = () => {
    setError("")
    void queryClient.resetQueries({ queryKey: ["managed-sessions"] })
    if (selected) {
      void queryClient.resetQueries({
        queryKey: ["managed-transcript", selected.id],
      })
      setDetailRefresh((current) => current + 1)
    }
  }

  const remove = async () => {
    if (!selected) return
    setPending(true)
    setError("")
    try {
      await deleteManagedSession(selected.id)
      setSelected((current) => (current?.id === selected.id ? null : current))
      const lists = { queryKey: ["managed-sessions"] }
      await queryClient.cancelQueries(lists)
      queryClient.setQueriesData<InfiniteData<ManagedSessionPage>>(
        lists,
        (data) =>
          data && {
            ...data,
            pages: data.pages.map((page) => ({
              ...page,
              items: page.items.filter((item) => item.id !== selected.id),
            })),
          },
      )
      void queryClient.resetQueries({
        ...lists,
        predicate: (query) => query.state.data === undefined,
      })
    } catch (e) {
      setError(
        e instanceof SessionRuntimeActiveError
          ? t("sessionManagement.stopRuntime")
          : String(e),
      )
    } finally {
      setPending(false)
      setConfirm(false)
    }
  }

  const showList = !isMobile || !selected
  const showDetail = !isMobile || Boolean(selected)

  return (
    <div className="flex h-full min-h-0 flex-col">
      <PageHeader
        title={t("sessionManagement.title")}
        subtitle={t("sessionManagement.subtitle")}
      >
        <Button
          variant="outline"
          size="sm"
          onClick={refresh}
          disabled={list.isFetching}
        >
          <IconRefresh
            className="size-3.5 motion-reduce:animate-none"
            aria-hidden="true"
          />
          {t("sessionManagement.refresh")}
        </Button>
      </PageHeader>
      <div className="flex min-h-0 flex-1 flex-col md:flex-row">
        {showList && (
          <section className="border-border flex min-h-0 flex-col border-b md:w-96 md:shrink-0 md:border-r md:border-b-0">
            <div className="p-3">
              <div className="relative">
                <IconSearch
                  className="text-muted-foreground pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2"
                  aria-hidden="true"
                />
                <Input
                  value={query}
                  onChange={(e) => setQuery(e.target.value)}
                  placeholder={t("sessionManagement.search")}
                  aria-label={t("sessionManagement.search")}
                  className="pr-9 pl-9"
                />
                {query && (
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon-xs"
                    className="text-muted-foreground absolute top-1/2 right-1.5 -translate-y-1/2"
                    onClick={() => setQuery("")}
                    aria-label={t("sessionManagement.clearSearch")}
                    title={t("sessionManagement.clearSearch")}
                  >
                    <IconX className="size-3.5" aria-hidden="true" />
                  </Button>
                )}
              </div>
            </div>
            <div
              ref={listRef}
              className="min-h-0 flex-1 overflow-auto px-3 pb-3"
              aria-busy={waitingForSearch || list.isFetching}
            >
              {waitingForSearch || list.isPending ? (
                <ListSkeleton rows={5} />
              ) : list.error ? (
                <ErrorState
                  title={t("sessionManagement.loadError")}
                  description={list.error.message}
                  retryLabel={t("sessionManagement.retry")}
                  onRetry={() => void list.refetch()}
                  retrying={list.isFetching}
                />
              ) : items.length === 0 ? (
                <EmptyState
                  title={t("sessionManagement.empty")}
                  description={t("sessionManagement.emptyDescription")}
                />
              ) : (
                <>
                  <div
                    className="relative"
                    style={{ height: virtualizer.getTotalSize() }}
                  >
                    {virtualizer.getVirtualItems().map((row) => {
                      const item = items[row.index]
                      const active = selected?.id === item.id
                      const values = Object.values(
                        item.scope.values ?? {},
                      ).join(" · ")
                      return (
                        <div
                          key={row.key}
                          ref={virtualizer.measureElement}
                          data-index={row.index}
                          className="absolute top-0 w-full pb-1"
                          style={{ transform: `translateY(${row.start}px)` }}
                        >
                          <button
                            type="button"
                            onClick={() => {
                              setError("")
                              setSelected(item)
                            }}
                            aria-current={active ? "true" : undefined}
                            className={`focus-visible:ring-ring flex min-h-20 w-full items-start gap-2.5 rounded-lg px-3 py-2.5 text-left transition-colors focus-visible:ring-2 focus-visible:outline-none ${
                              active
                                ? "bg-secondary text-foreground"
                                : "hover:bg-muted/60"
                            }`}
                          >
                            <span className="bg-muted text-foreground mt-0.5 flex size-8 shrink-0 items-center justify-center rounded-md">
                              <ChannelIcon
                                name={item.scope.channel ?? ""}
                                className="size-4"
                              />
                            </span>
                            <span className="min-w-0 flex-1">
                              <span className="flex items-baseline justify-between gap-2">
                                <span className="text-foreground truncate text-sm font-medium">
                                  {item.scope.channel ||
                                    t("sessionManagement.unknown")}
                                  {item.scope.agent_id
                                    ? ` · ${item.scope.agent_id}`
                                    : ""}
                                </span>
                                <span className="text-muted-foreground shrink-0 text-xs">
                                  {new Date(item.updated).toLocaleDateString()}
                                </span>
                              </span>
                              <span className="text-muted-foreground mt-0.5 block truncate text-xs">
                                {values || item.key}
                              </span>
                              <span className="text-muted-foreground mt-1 block text-xs">
                                {new Date(item.updated).toLocaleTimeString(
                                  undefined,
                                  { hour: "2-digit", minute: "2-digit" },
                                )}{" "}
                                ·{" "}
                                {t("sessionManagement.messages", {
                                  count: item.count,
                                })}
                              </span>
                            </span>
                          </button>
                        </div>
                      )
                    })}
                  </div>
                  {(list.hasNextPage || list.error) && (
                    <Button
                      className="mt-2"
                      variant="outline"
                      size="sm"
                      disabled={list.isFetching}
                      onClick={() =>
                        void (list.hasNextPage
                          ? list.fetchNextPage()
                          : list.refetch())
                      }
                    >
                      {t(
                        list.error
                          ? "sessionManagement.retry"
                          : "sessionManagement.more",
                      )}
                    </Button>
                  )}
                </>
              )}
            </div>
          </section>
        )}
        {showDetail && (
          <section className="flex min-h-0 min-w-0 flex-1 flex-col">
            {error && (
              <div
                role="alert"
                className="text-destructive border-destructive/20 border-b px-4 py-2 text-sm"
              >
                {error}
              </div>
            )}
            {!selected ? (
              <EmptyState
                title={t("sessionManagement.select")}
                description={t("sessionManagement.selectDescription")}
                className="flex-1"
              />
            ) : (
              <ManagedTranscript
                key={selected.id + ":" + detailRefresh}
                selected={selected}
                onDelete={() => setConfirm(true)}
                pending={pending}
                onBack={isMobile ? () => setSelected(null) : undefined}
              />
            )}
          </section>
        )}
      </div>
      <AlertDialog open={confirm} onOpenChange={setConfirm}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>
              {t("sessionManagement.deleteTitle")}
            </AlertDialogTitle>
            <AlertDialogDescription>
              {t("sessionManagement.deleteDescription")}
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>
              {t("sessionManagement.cancel")}
            </AlertDialogCancel>
            <AlertDialogAction
              onClick={(e) => {
                e.preventDefault()
                void remove()
              }}
              disabled={pending}
            >
              {t("sessionManagement.delete")}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </div>
  )
}
