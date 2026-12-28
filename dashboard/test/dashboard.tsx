import { AsyncLocalStorage } from "node:async_hooks"
import { act, render } from "@testing-library/react"
import { onTestFinished, vi } from "vitest"
import { App } from "@/App"
import { createApp } from "../server/app.ts"

const checkerUrl = new URL("http://checker.test:9091")
const dashboardUrl = new URL("http://dashboard.test")

export type FakeChecker = (request: Request) => Response | Promise<Response>

export async function openDashboard(checker: FakeChecker, serverDelay = 0) {
  vi.useFakeTimers()
  const server = createApp(checkerUrl, import.meta.dirname)
  const insideServer = new AsyncLocalStorage<boolean>()
  const mistakes: unknown[] = []
  let running = true
  let open = 0

  async function askChecker(request: Request) {
    try {
      return await checker(request)
    } catch (error) {
      if (error instanceof Error && error.name === "AssertionError") {
        mistakes.push(error)
      }
      throw error
    }
  }

  vi.stubGlobal("fetch", async (input: string | URL, init: RequestInit = {}) => {
    const { signal, ...options } = init
    const fromServer = insideServer.getStore() === true
    const request = new Request(
      fromServer ? input : new URL(input, dashboardUrl),
      options
    )
    const expectedOrigin = fromServer ? checkerUrl.origin : dashboardUrl.origin
    if (new URL(request.url).origin !== expectedOrigin) {
      const mistake = new Error(
        `the ${fromServer ? "server" : "page"} sent a request to ${request.url}`
      )
      mistakes.push(mistake)
      throw mistake
    }
    if (!fromServer && !running) {
      throw new TypeError("Failed to fetch")
    }
    const answer = answerUntilAborted(
      () =>
        fromServer
          ? askChecker(request)
          : insideServer.run(true, async () => {
              if (serverDelay > 0) {
                await new Promise((resolve) => setTimeout(resolve, serverDelay))
              }
              return server.fetch(request)
            }),
      signal
    )
    if (fromServer) {
      return answer
    }
    open++
    return answer.finally(() => open--)
  })

  onTestFinished(() => {
    if (mistakes.length > 0) {
      throw mistakes[0]
    }
  })

  render(<App />)
  await advance(0)

  return {
    stopServer: () => {
      running = false
    },
    startServer: () => {
      running = true
    },
    slowServerBy: (milliseconds: number) => {
      serverDelay = milliseconds
    },
    openRequests: () => open,
  }
}

export function holdAnswers() {
  const requests: {
    resolve: (response: Response) => void
    reject: (reason: Error) => void
  }[] = []
  return {
    requests,
    checker: () =>
      new Promise<Response>((resolve, reject) => {
        requests.push({ resolve, reject })
      }),
  }
}

export async function hideTab() {
  await setTab("hidden")
}

export async function showTab() {
  await setTab("visible")
}

export async function advance(milliseconds: number) {
  await act(async () => {
    await vi.advanceTimersByTimeAsync(milliseconds)
  })
}

async function setTab(state: DocumentVisibilityState) {
  Object.defineProperties(document, {
    visibilityState: { configurable: true, value: state },
    hidden: { configurable: true, value: state === "hidden" },
  })
  await act(async () => {
    document.dispatchEvent(new Event("visibilitychange"))
  })
}

async function answerUntilAborted(
  answer: () => Response | Promise<Response>,
  signal: AbortSignal | null | undefined
) {
  if (!signal) {
    return answer()
  }
  signal.throwIfAborted()
  const aborted = new Promise<never>((_, reject) => {
    signal.addEventListener("abort", () => reject(signal.reason))
  })
  aborted.catch(() => {})
  const response = await Promise.race([answer(), aborted])
  if (!response.body) {
    return response
  }
  const reader = response.body.getReader()
  const body = new ReadableStream<Uint8Array>({
    async pull(controller) {
      const { done, value } = await Promise.race([reader.read(), aborted])
      if (done) {
        controller.close()
      } else {
        controller.enqueue(value)
      }
    },
    cancel: (reason) => reader.cancel(reason),
  })
  return new Response(body, response)
}
