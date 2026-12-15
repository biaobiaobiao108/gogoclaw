import { expect, test } from "bun:test"

import { getDefaultStore } from "jotai"

import { getChatState, updateChatStore } from "@/store/chat"
import { gatewayAtom } from "@/store/gateway"

import {
  connectChat,
  disconnectChat,
  loadOlderChatHistory,
  newChatSession,
  refreshActiveSessionHistory,
  retryChatMessage,
  sendChatMessage,
  setChatConnectionSuspended,
  switchChatSession,
} from "./controller"
import type { PicoMessage } from "./protocol"

async function withConnectedChat(
  run: (
    receive: (message: PicoMessage) => void,
    sent: PicoMessage[],
  ) => Promise<void>,
) {
  const originalSocket = globalThis.WebSocket
  const originalWindow = Object.getOwnPropertyDescriptor(globalThis, "window")
  const originalGateway = getDefaultStore().get(gatewayAtom)
  const sent: PicoMessage[] = []
  let socket: Socket
  class Socket {
    static OPEN = 1
    static CONNECTING = 0
    readyState = 1
    onopen = null
    onmessage: ((event: { data: string }) => void) | null = null
    onclose = null
    onerror = null
    send(data: string) {
      sent.push(JSON.parse(data) as PicoMessage)
    }
    close() {}
    constructor() {
      socket = this
    }
  }
  globalThis.WebSocket = Socket as unknown as typeof WebSocket
  Object.defineProperty(globalThis, "window", {
    configurable: true,
    value: {
      location: new URL("http://localhost/chat"),
      history: { state: null, replaceState() {} },
    },
  })
  getDefaultStore().set(gatewayAtom, { ...originalGateway, status: "running" })
  updateChatStore({
    hasHydratedActiveSession: true,
    isTyping: false,
    activeTurn: undefined,
  })
  try {
    await connectChat()
    await run(
      (message) => socket.onmessage?.({ data: JSON.stringify(message) }),
      sent,
    )
  } finally {
    disconnectChat()
    globalThis.WebSocket = originalSocket
    if (originalWindow)
      Object.defineProperty(globalThis, "window", originalWindow)
    else Reflect.deleteProperty(globalThis, "window")
    getDefaultStore().set(gatewayAtom, originalGateway)
  }
}

test("editing replaces the target message without retaining its old copy", async () => {
  await withConnectedChat(async () => {
    updateChatStore({
      messages: [
        { id: "user", role: "user", content: "old", timestamp: 1 },
        { id: "answer", role: "assistant", content: "answer", timestamp: 2 },
      ],
    })
    expect(
      sendChatMessage({
        content: "edited",
        action: "edit",
        targetMessageId: "user",
      }),
    ).toBe(true)
    expect(getChatState().messages).toHaveLength(1)
    expect(getChatState().messages[0]).toMatchObject({
      id: "user",
      content: "edited",
      deliveryStatus: "sending",
    })
  })
})

test("retry after a disconnect resends the original edit request", async () => {
  await withConnectedChat(async (receive, sent) => {
    updateChatStore({
      messages: [{ id: "user", role: "user", content: "old", timestamp: 1 }],
      activeProjectId: "original-project",
      historyTurn: undefined,
    })
    expect(
      sendChatMessage({
        content: "edited",
        thinkingLevel: "high",
        action: "edit",
        targetMessageId: "user",
      }),
    ).toBe(true)
    const original = sent.at(-1)
    expect(original?.payload).toMatchObject({
      edit_message_id: "user",
      project_id: "original-project",
      thinking_level: "high",
    })
    disconnectChat()
    updateChatStore({ activeProjectId: "other-project" })
    await connectChat()
    const originalFetch = globalThis.fetch
    let historyRequests = 0
    globalThis.fetch = (async () => {
      historyRequests += 1
      return Response.json({
        messages: [{ message_id: "user", role: "user", content: "old" }],
      })
    }) as unknown as typeof fetch
    try {
      receive({
        type: "turn.status",
        payload: {
          active: false,
          last_turn: { turn_id: "earlier-turn", status: "completed" },
        },
      })
      await Bun.sleep(0)
    } finally {
      globalThis.fetch = originalFetch
    }
    expect(historyRequests).toBe(0)
    expect(getChatState().messages[0]?.deliveryStatus).toBe("unknown")
    expect(retryChatMessage("user")).toBe(true)
    expect(sent.at(-1)).toEqual(original)
    receive({
      type: "message.ack",
      payload: {
        request_id: original?.id,
        target_message_id: "user",
        status: "accepted",
      },
    })
    expect(getChatState().messages[0]?.deliveryStatus).toBe("accepted")
    expect(retryChatMessage("user")).toBe(false)
    updateChatStore({ activeProjectId: undefined })
  })
})

test("a history refresh cannot overwrite a message sent while it was pending", async () => {
  const originalFetch = globalThis.fetch
  let finish!: (response: Response) => void
  globalThis.fetch = ((_url: string | URL | Request) =>
    new Promise<Response>((resolve) => {
      finish = resolve
    })) as typeof fetch
  try {
    await withConnectedChat(async () => {
      updateChatStore({ messages: [] })
      const refresh = refreshActiveSessionHistory()
      expect(sendChatMessage({ content: "next question" })).toBe(true)
      updateChatStore({
        activeTurn: { turnId: "new-turn", phase: "llm", iteration: 1 },
        pendingApproval: { id: "approval", tool: "exec" },
      })
      finish(Response.json({ messages: [], updated: "2026-01-01" }))
      await refresh
      expect(getChatState().messages[0]?.content).toBe("next question")
      expect(getChatState().activeTurn?.turnId).toBe("new-turn")
      expect(getChatState().pendingApproval?.id).toBe("approval")
      expect(getChatState().isTyping).toBe(true)
    })
  } finally {
    globalThis.fetch = originalFetch
  }
})

test("the latest history refresh wins when responses arrive out of order", async () => {
  const originalFetch = globalThis.fetch
  const pending: ((response: Response) => void)[] = []
  globalThis.fetch = ((_url: string | URL | Request) =>
    new Promise<Response>((resolve) => {
      pending.push(resolve)
    })) as typeof fetch
  updateChatStore({ messages: [], isTyping: false, activeTurn: undefined })
  try {
    const first = refreshActiveSessionHistory()
    const second = refreshActiveSessionHistory()
    pending[1](
      Response.json({
        messages: [
          { message_id: "latest", role: "assistant", content: "latest" },
        ],
        updated: "2026-01-01",
      }),
    )
    await second
    pending[0](Response.json({ messages: [], updated: "2026-01-01" }))
    await first
    expect(getChatState().messages[0]?.id).toBe("latest")
  } finally {
    globalThis.fetch = originalFetch
  }
})

test("settled history clears a stale typing indicator when no new work arrives", async () => {
  const originalFetch = globalThis.fetch
  globalThis.fetch = ((_url: string | URL | Request) =>
    Promise.resolve(
      Response.json({
        messages: [
          { message_id: "recovered", role: "assistant", content: "finished" },
        ],
        updated: "2026-01-01",
      }),
    )) as typeof fetch
  try {
    updateChatStore({ messages: [], isTyping: true, activeTurn: undefined })
    await refreshActiveSessionHistory()
    expect(getChatState().messages[0]?.id).toBe("recovered")
    expect(getChatState().isTyping).toBe(false)
  } finally {
    globalThis.fetch = originalFetch
  }
})

test("the first idle socket status recovers a continuation missed during reload", async () => {
  const originalFetch = globalThis.fetch
  let requests = 0
  globalThis.fetch = (async (_url: string | URL | Request) => {
    requests += 1
    return Response.json({
      messages: [
        { message_id: "partial", role: "assistant", content: "partial" },
        { message_id: "continuation", role: "assistant", content: "finished" },
      ],
      updated: "2026-01-01",
      turn: { turn_id: "resumed-turn", status: "completed" },
    })
  }) as typeof fetch
  try {
    await withConnectedChat(async (receive) => {
      updateChatStore({
        messages: [
          {
            id: "partial",
            role: "assistant",
            content: "partial",
            timestamp: 1,
          },
        ],
        historyTurn: { turnId: "first-turn", status: "interrupted" },
      })
      const status: PicoMessage = {
        type: "turn.status",
        payload: {
          active: false,
          last_turn: {
            turn_id: "resumed-turn",
            status: "completed",
            end_reason: "completed",
          },
        },
      }
      receive(status)
      await Bun.sleep(0)
      expect(getChatState().messages.map((message) => message.id)).toEqual([
        "partial",
        "continuation",
      ])
      receive(status)
      expect(requests).toBe(1)
    })
  } finally {
    globalThis.fetch = originalFetch
  }
})

test("switching sessions clears history errors and ignores stale pagination", async () => {
  const originalFetch = globalThis.fetch
  let finishOlder!: (response: Response) => void
  globalThis.fetch = ((url: string | URL | Request) => {
    if (String(url).includes("cursor="))
      return new Promise<Response>((resolve) => {
        finishOlder = resolve
      })
    return Promise.resolve(
      Response.json({ messages: [], updated: "2026-01-01" }),
    )
  }) as typeof fetch
  try {
    updateChatStore({
      historyCursor: "old",
      hasOlderHistory: true,
      historyError: true,
    })
    const older = loadOlderChatHistory()
    await switchChatSession("pagination-target")
    expect(getChatState().historyError).toBe(false)
    expect(getChatState().isLoadingOlderHistory).toBe(false)
    updateChatStore({ isLoadingOlderHistory: true })
    finishOlder(Response.json({ messages: [], updated: "2026-01-01" }))
    expect(await older).toBe(false)
    expect(getChatState().isLoadingOlderHistory).toBe(true)
  } finally {
    updateChatStore({ isLoadingOlderHistory: false })
    globalThis.fetch = originalFetch
  }
})

test("new chat creates a distinct session even when the current history is empty", async () => {
  updateChatStore({ messages: [] })
  const previous = getChatState().activeSessionId
  await newChatSession()
  expect(getChatState().activeSessionId).not.toBe(previous)
})

test("new chat does not persist a session id before it exists on the server", async () => {
  const originalStorage = Object.getOwnPropertyDescriptor(
    globalThis,
    "localStorage",
  )
  const values = new Map<string, string>()
  Object.defineProperty(globalThis, "localStorage", {
    configurable: true,
    value: {
      getItem: (key: string) => values.get(key) ?? null,
      setItem: (key: string, value: string) => values.set(key, value),
      removeItem: (key: string) => values.delete(key),
    },
  })
  try {
    values.set("gogoclaw:last-session-id", "saved-session")
    await newChatSession()
    expect(values.has("gogoclaw:last-session-id")).toBe(false)
  } finally {
    if (originalStorage) {
      Object.defineProperty(globalThis, "localStorage", originalStorage)
    } else {
      Reflect.deleteProperty(globalThis, "localStorage")
    }
  }
})

test("the latest session selection wins when history requests finish out of order", async () => {
  const originalFetch = globalThis.fetch
  const pending = new Map<string, (response: Response) => void>()
  globalThis.fetch = ((url: string | URL | Request) =>
    new Promise<Response>((resolve) => {
      pending.set(String(url), resolve)
    })) as typeof fetch
  try {
    const first = switchChatSession("review-session-a")
    const second = switchChatSession("review-session-b")
    const resolve = (id: string) => {
      const entry = [...pending.entries()].find(([url]) => url.includes(id))
      if (!entry) throw new Error(`missing request for ${id}`)
      entry[1](Response.json({ messages: [], updated: "2026-01-01" }))
    }
    resolve("review-session-b")
    await second
    resolve("review-session-a")
    await first
    expect(getChatState().activeSessionId).toBe("review-session-b")
    expect(getChatState().isHistoryLoading).toBe(false)
    await newChatSession()
  } finally {
    globalThis.fetch = originalFetch
  }
})

test("read-only connection suspension blocks reconnect until cleared", async () => {
  const originalSocket = globalThis.WebSocket
  const originalWindow = Object.getOwnPropertyDescriptor(globalThis, "window")
  const originalGateway = getDefaultStore().get(gatewayAtom)
  let constructed = 0
  class Socket {
    static CONNECTING = 0
    static OPEN = 1
    readyState = 0
    onopen = null
    onmessage: ((event: { data: string }) => void) | null = null
    onclose = null
    onerror = null
    constructor() {
      constructed += 1
    }
    send() {}
    close() {
      this.readyState = 3
    }
  }
  globalThis.WebSocket = Socket as unknown as typeof WebSocket
  Object.defineProperty(globalThis, "window", {
    configurable: true,
    value: { location: new URL("http://localhost/bots/main") },
  })
  getDefaultStore().set(gatewayAtom, { ...originalGateway, status: "running" })
  updateChatStore({
    hasHydratedActiveSession: true,
    conversationKind: "web",
  })
  try {
    setChatConnectionSuspended(true)
    await connectChat()
    expect(constructed).toBe(0)

    setChatConnectionSuspended(false)
    expect(constructed).toBe(1)
  } finally {
    setChatConnectionSuspended(true)
    getDefaultStore().set(gatewayAtom, originalGateway)
    setChatConnectionSuspended(false)
    disconnectChat()
    globalThis.WebSocket = originalSocket
    if (originalWindow) {
      Object.defineProperty(globalThis, "window", originalWindow)
    } else {
      Reflect.deleteProperty(globalThis, "window")
    }
  }
})
