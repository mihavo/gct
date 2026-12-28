import { expect, test, vi } from "vitest"
import { createApp } from "../server/app.ts"

const hanging: Record<string, () => Promise<Response>> = {
  "never answers": () => new Promise(() => {}),
  "stops halfway through its answer": async () =>
    new Response(new ReadableStream({})),
}

test.each(Object.entries(hanging))(
  "the Node server lets go of a checker that %s after five seconds",
  async (_, answer) => {
    vi.useFakeTimers()
    const signals: AbortSignal[] = []
    vi.stubGlobal("fetch", async (_: URL, { signal }: { signal: AbortSignal }) => {
      signals.push(signal)
      const aborted = new Promise<never>((_, reject) => {
        signal.addEventListener("abort", () => reject(signal.reason))
      })
      aborted.catch(() => {})
      const response = await Promise.race([answer(), aborted])
      vi.spyOn(response, "text").mockReturnValue(aborted)
      return response
    })
    const app = createApp(new URL("http://checker.test:9091"), import.meta.dirname)
    let status: number | undefined
    void Promise.resolve(app.request("/api/targets")).then((response) => {
      status = response.status
    })

    await vi.advanceTimersByTimeAsync(4999)
    expect(signals.map(({ aborted }) => aborted)).toEqual([false])
    expect(status).toBeUndefined()

    await vi.advanceTimersByTimeAsync(1)
    expect(signals.map(({ aborted }) => aborted)).toEqual([true])
    expect(status).toBe(502)
  }
)
