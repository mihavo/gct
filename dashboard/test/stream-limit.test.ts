import { beforeEach, describe, expect, test, vi } from "vitest"
import { createApp } from "../server/app.ts"

const programUrl = new URL("http://program.test:9000")

type Ask = (signal: AbortSignal) => Response | Promise<Response>

beforeEach(() => {
  vi.useFakeTimers()
})

function open(address: string, answer: Ask, reader?: AbortSignal) {
  const signals: AbortSignal[] = []
  vi.stubGlobal("fetch", async (_: URL, { signal }: { signal: AbortSignal }) => {
    signal.throwIfAborted()
    signals.push(signal)
    const aborted = new Promise<never>((_, reject) => {
      signal.addEventListener("abort", () => reject(signal.reason))
    })
    aborted.catch(() => {})
    const response = await Promise.race([answer(signal), aborted])
    vi.spyOn(response, "text").mockReturnValue(aborted)
    return response
  })
  const app = createApp(programUrl, import.meta.dirname, {
    gateUrl: programUrl,
    tailerUrl: programUrl,
  })
  const request = new Request(new URL(address, "http://dashboard.test"))
  if (reader) {
    Object.defineProperty(request, "signal", { value: reader })
  }
  const got: { response?: Response } = {}
  void Promise.resolve(app.fetch(request)).then((response) => {
    got.response = response
  })
  return { signals, got }
}

function countPulls() {
  const count = { pulls: 0, cancelled: false }
  const body = new ReadableStream<Uint8Array>(
    {
      pull(controller) {
        count.pulls++
        controller.enqueue(new Uint8Array([count.pulls]))
      },
      cancel() {
        count.cancelled = true
      },
    },
    { highWaterMark: 0 }
  )
  return { count, body }
}

describe.each(["/api/lines", "/api/routes"])("%s", (address) => {
  test("gives up on a program that never answers after five seconds", async () => {
    const { signals, got } = open(address, () => new Promise(() => {}))

    await vi.advanceTimersByTimeAsync(4999)
    expect(signals.map(({ aborted }) => aborted)).toEqual([false])
    expect(got.response).toBeUndefined()

    await vi.advanceTimersByTimeAsync(1)
    expect(signals.map(({ aborted }) => aborted)).toEqual([true])
    expect(got.response?.status).toBe(502)
  })
})

test("the gate's answer also has to be complete after five seconds", async () => {
  const { signals, got } = open(
    "/api/routes",
    () => new Response(new ReadableStream({}))
  )

  await vi.advanceTimersByTimeAsync(4999)
  expect(got.response).toBeUndefined()
  await vi.advanceTimersByTimeAsync(1)
  expect(signals.map(({ aborted }) => aborted)).toEqual([true])
  expect(got.response?.status).toBe(502)
})

test("the limit ends when the stream starts, however long it lasts", async () => {
  let send!: (piece: Uint8Array) => void
  const { signals, got } = open(
    "/api/lines",
    () =>
      new Promise((resolve) => {
        const body = new ReadableStream<Uint8Array>({
          start(controller) {
            send = (piece) => controller.enqueue(piece)
          },
        })
        setTimeout(() => resolve(new Response(body)), 4999)
      })
  )
  await vi.advanceTimersByTimeAsync(4999)
  expect(got.response?.status).toBe(200)
  const reader = got.response!.body!.getReader()

  for (const hours of [0.002, 1, 24]) {
    await vi.advanceTimersByTimeAsync(hours * 3_600_000)
    expect(signals.map(({ aborted }) => aborted)).toEqual([false])
    send(new Uint8Array([hours]))
    expect(await reader.read()).toEqual({
      done: false,
      value: new Uint8Array([hours]),
    })
  }
})

test("the tailer is asked for a line only when the browser takes one", async () => {
  const { count, body } = countPulls()
  const { got } = open("/api/lines", () => new Response(body))
  await vi.advanceTimersByTimeAsync(60_000)
  expect(count.pulls).toBeLessThanOrEqual(1)

  const reader = got.response!.body!.getReader()
  for (let taken = 1; taken <= 5; taken++) {
    expect((await reader.read()).value).toEqual(new Uint8Array([taken]))
    await vi.advanceTimersByTimeAsync(60_000)
    expect(count.pulls).toBeLessThanOrEqual(taken + 1)
  }
})

describe("a browser that leaves", () => {
  test("before the tailer is asked leaves no request behind", async () => {
    const { signals, got } = open(
      "/api/lines",
      () => new Promise(() => {}),
      AbortSignal.abort()
    )

    await vi.advanceTimersByTimeAsync(1)

    expect(signals.filter(({ aborted }) => !aborted)).toEqual([])
    expect(got.response?.status).toBe(502)
  })

  test.each(["its connection ends", "it cancels the answer"])(
    "ends the request to the tailer when %s",
    async (how) => {
      const browser = new AbortController()
      const { signals, got } = open(
        "/api/lines",
        () => new Response(new ReadableStream({})),
        browser.signal
      )
      await vi.advanceTimersByTimeAsync(1)
      expect(signals.map(({ aborted }) => aborted)).toEqual([false])

      if (how === "its connection ends") {
        browser.abort()
      } else {
        await got.response!.body!.cancel()
      }

      expect(signals.map(({ aborted }) => aborted)).toEqual([true])
    }
  )
})
