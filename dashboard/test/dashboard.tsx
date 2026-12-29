import { AsyncLocalStorage } from "node:async_hooks"
import path from "node:path"
import { act, fireEvent, render, screen, within } from "@testing-library/react"
import { onTestFinished, vi } from "vitest"
import { App } from "@/App"
import { goTo } from "@/usePlace"
import { createApp } from "../server/app.ts"

const dashboardUrl = new URL("http://dashboard.test")
const programUrls = {
  checker: new URL("http://checker.test:9091"),
  gate: new URL("http://gate.test:9092"),
  tailer: new URL("http://tailer.test:9093"),
}

const outside = "outside the dashboard"

export type FakeProgram = (request: Request) => Response | Promise<Response>

export type FakeChecker = FakeProgram

type Setting = {
  checker?: FakeProgram
  gate?: FakeProgram
  tailer?: FakeProgram
  serverDelay?: number
}

export function openDashboard(checker: FakeChecker, serverDelay = 0) {
  return openDashboardAt("/", { checker, serverDelay })
}

export async function openDashboardAt(
  address: string,
  { serverDelay = 0, ...programs }: Setting = {}
) {
  vi.useFakeTimers()
  const server = createApp(
    programUrls.checker,
    path.join(import.meta.dirname, ".."),
    {
      gateUrl: programs.gate && programUrls.gate,
      tailerUrl: programs.tailer && programUrls.tailer,
    }
  )
  const insideServer = new AsyncLocalStorage<boolean>()
  const mistakes: unknown[] = []
  let serverRun = new AbortController()
  let open = 0
  let openAtTailer = 0

  function addMistake(message: string) {
    const mistake = new Error(message)
    mistakes.push(mistake)
    return mistake
  }

  async function askProgram(request: Request) {
    const { origin } = new URL(request.url)
    const name = (["checker", "gate", "tailer"] as const).find(
      (name) => programUrls[name].origin === origin
    )
    if (!name) {
      throw addMistake(`the server sent a request to ${request.url}`)
    }
    const program = programs[name]
    if (!program) {
      throw addMistake(`the server asked the ${name}, which this test has not`)
    }
    try {
      return await program(request)
    } catch (error) {
      if (error instanceof Error && error.name === "AssertionError") {
        mistakes.push(error)
      }
      throw error
    }
  }

  async function askServer(request: Request) {
    if (serverDelay > 0) {
      await new Promise((resolve) => setTimeout(resolve, serverDelay))
    }
    return server.fetch(request)
  }

  vi.stubGlobal("fetch", async (input: string | URL, init: RequestInit = {}) => {
    const { signal, ...options } = init
    const fromServer = insideServer.getStore() === true
    const request = new Request(
      fromServer ? input : new URL(input, dashboardUrl),
      options
    )
    if (signal) {
      Object.defineProperty(request, "signal", { value: signal })
    }
    if (fromServer) {
      const count = new URL(request.url).origin === programUrls.tailer.origin
      openAtTailer += count ? 1 : 0
      return connect(
        () => askProgram(request),
        () => {
          openAtTailer -= count ? 1 : 0
        },
        signal
      )
    }
    if (new URL(request.url).origin !== dashboardUrl.origin) {
      throw addMistake(`the page sent a request to ${request.url}`)
    }
    if (serverRun.signal.aborted) {
      throw new TypeError("Failed to fetch")
    }
    open++
    return connect(
      () => insideServer.run(true, () => askServer(request)),
      () => {
        open--
      },
      signal,
      serverRun.signal
    )
  })

  onTestFinished(async () => {
    await new Promise((resolve) => setImmediate(resolve))
    if (openAtTailer > 0) {
      addMistake("a stream to the tailer is still open after the page is gone")
    }
    if (mistakes.length > 0) {
      throw mistakes[0]
    }
  })

  await loadDocument(address, (request) => server.fetch(request))
  render(<App />)
  await advance(0)

  return {
    stopServer: () => {
      serverRun.abort(new TypeError("network error"))
    },
    startServer: () => {
      serverRun = new AbortController()
    },
    slowServerBy: (milliseconds: number) => {
      serverDelay = milliseconds
    },
    openRequests: () => open,
  }
}

export function holdAnswers() {
  const requests: {
    request: Request
    resolve: (response: Response) => void
    reject: (reason: Error) => void
  }[] = []
  const program = (request: Request) =>
    new Promise<Response>((resolve, reject) => {
      requests.push({ request, resolve, reject })
    })
  return { requests, program, checker: program }
}

export type HeldStream = {
  request: Request
  isOpen: () => boolean
  send: (piece: string | Uint8Array<ArrayBuffer>) => void
  end: () => void
  breakOff: () => void
}

export function holdStreams() {
  const streams: HeldStream[] = []

  function program(request: Request) {
    const encoder = new TextEncoder()
    let isOpen = true
    let controller!: ReadableStreamDefaultController<Uint8Array>
    const body = new ReadableStream<Uint8Array<ArrayBuffer>>({
      start: (given) => {
        controller = given
      },
      cancel: () => {
        isOpen = false
      },
    })

    function whileOpen(action: () => void) {
      if (isOpen) {
        action()
      }
    }

    streams.push({
      request,
      isOpen: () => isOpen,
      send: (piece) =>
        whileOpen(() =>
          controller.enqueue(
            typeof piece === "string" ? encoder.encode(piece) : piece
          )
        ),
      end: () =>
        whileOpen(() => {
          isOpen = false
          controller.close()
        }),
      breakOff: () =>
        whileOpen(() => {
          isOpen = false
          controller.error(new TypeError("terminated"))
        }),
    })
    return new Response(body, {
      headers: { "Content-Type": "text/event-stream" },
    })
  }

  return {
    streams,
    program,
    openStreams: () => streams.filter((stream) => stream.isOpen()),
  }
}

export async function openPage(name: string) {
  const navigation = screen.getByRole("navigation", { name: "Pages" })
  if (fireEvent.click(within(navigation).getByRole("link", { name }))) {
    throw new Error(`the link to ${name} loads the document again`)
  }
  await advance(0)
}

export async function followLink(address: string) {
  await act(async () => goTo(address))
  await advance(0)
}

export async function goBack() {
  await travel(() => window.history.back())
}

export async function goForward() {
  await travel(() => window.history.forward())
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

async function travel(move: () => void) {
  let arrived = false
  const arrive = () => {
    arrived = true
  }
  window.addEventListener("popstate", arrive, { once: true })
  await act(async () => {
    move()
    await vi.advanceTimersByTimeAsync(1)
  })
  window.removeEventListener("popstate", arrive)
  if (!arrived || window.history.state === outside) {
    throw new Error("there is no page in that direction")
  }
}

function forgetDocument() {
  document.head.querySelectorAll("meta").forEach((meta) => meta.remove())
  window.history.replaceState(outside, "", "/")
}

async function loadDocument(
  address: string,
  ask: (request: Request) => Response | Promise<Response>
) {
  forgetDocument()
  const response = await ask(new Request(new URL(address, dashboardUrl)))
  if (response.status !== 200) {
    throw new Error(`the server answered ${response.status} for ${address}`)
  }
  const { head } = new DOMParser().parseFromString(
    await response.text(),
    "text/html"
  )
  document.head.append(...head.querySelectorAll("meta"))
  window.history.pushState(null, "", address)
}

async function connect(
  answer: () => Response | Promise<Response>,
  onClosed: () => void,
  requestSignal?: AbortSignal | null,
  serverSignal?: AbortSignal
) {
  let closed = false
  const close = () => {
    if (!closed) {
      closed = true
      onClosed()
    }
  }
  if (requestSignal?.aborted) {
    close()
    throw requestSignal.reason
  }
  const cut = whenAborted(requestSignal, serverSignal)
  cut.catch(close)
  const answered = Promise.resolve().then(answer)
  const response = await Promise.race([answered, cut]).catch((reason) => {
    close()
    answered.then(({ body }) => body?.cancel(reason)).catch(() => {})
    throw reason
  })
  if (!response.body) {
    close()
    return response
  }
  const reader = response.body.getReader()
  const body = new ReadableStream<Uint8Array>(
    {
      start(controller) {
        cut.catch((reason) => {
          controller.error(reason)
          reader.cancel(reason).catch(() => {})
        })
      },
      async pull(controller) {
        try {
          const { done, value } = await reader.read()
          if (done) {
            close()
            controller.close()
          } else {
            controller.enqueue(value)
          }
        } catch (error) {
          close()
          throw error
        }
      },
      cancel(reason) {
        close()
        return reader.cancel(reason)
      },
    },
    { highWaterMark: 16 }
  )
  return new Response(body, response)
}

function whenAborted(...signals: (AbortSignal | null | undefined)[]) {
  const aborted = new Promise<never>((_, reject) => {
    for (const signal of signals) {
      if (signal?.aborted) {
        reject(signal.reason)
      }
      signal?.addEventListener("abort", () => reject(signal.reason))
    }
  })
  aborted.catch(() => {})
  return aborted
}
