import { act, render } from "@testing-library/react"
import { vi } from "vitest"
import { App } from "@/App"
import { createApp } from "../server/app.ts"

const checkerUrl = new URL("http://checker.test:9091")
const dashboardUrl = new URL("http://dashboard.test")

export type FakeChecker = (request: Request) => Response | Promise<Response>

export async function openDashboard(checker: FakeChecker) {
  vi.useFakeTimers()
  const server = createApp(checkerUrl, import.meta.dirname)

  vi.stubGlobal("fetch", async (input: string | URL, init: RequestInit = {}) => {
    const { signal, ...options } = init
    const request = new Request(new URL(input, dashboardUrl), options)
    switch (new URL(request.url).origin) {
      case checkerUrl.origin:
        return answerUntilAborted(() => checker(request), signal)
      case dashboardUrl.origin:
        return answerUntilAborted(() => server.fetch(request), signal)
      default:
        throw new Error(`unexpected request to ${request.url}`)
    }
  })

  render(<App />)
  await advance(0)
}

export async function advance(milliseconds: number) {
  await act(async () => {
    await vi.advanceTimersByTimeAsync(milliseconds)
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
