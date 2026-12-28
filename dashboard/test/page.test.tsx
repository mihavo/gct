import { readFile } from "node:fs/promises"
import path from "node:path"
import { act, render, screen } from "@testing-library/react"
import { describe, expect, onTestFinished, test, vi } from "vitest"
import { App } from "@/App"
import { advance, openDashboard } from "./dashboard"

const answer = {
  now: "2026-12-28T14:02:09.123456Z",
  stale: false,
  failure_threshold: 2,
  targets: [
    {
      name: "orders",
      health: "unhealthy",
      result: "UNREACHABLE",
      duration_ms: 1,
      failed_in_a_row: 30,
      probed_at: "2026-12-28T14:02:07.5Z",
    },
    {
      name: "inventory",
      health: "healthy",
      result: "FAIL",
      status: 503,
      duration_ms: 5,
      failed_in_a_row: 1,
      probed_at: "2026-12-28T14:02:08Z",
    },
    {
      name: "search",
      health: "unknown",
      result: "PENDING",
      failed_in_a_row: 0,
    },
  ],
}

const encoder = new TextEncoder()

function never() {
  return new Promise<Response>(() => {})
}

function wait(milliseconds: number) {
  return new Promise((resolve) => setTimeout(resolve, milliseconds))
}

function rows() {
  return screen.queryAllByRole("listitem").map((row) =>
    Array.from(row.children, (part) => part.textContent)
      .filter(Boolean)
      .join(" ")
  )
}

function pageText() {
  return document.body.textContent
}

function expectLoading() {
  expect(pageText()).toContain("Loading targets")
  expect(screen.queryByRole("alert")).toBeNull()
  expect(rows()).toEqual([])
}

function expectUnreachable() {
  expect(screen.getByRole("alert").textContent).toBe("Can't reach the checker")
  expect(pageText()).not.toContain("Loading")
  expect(rows()).toEqual([])
}

describe("the targets", () => {
  test("are listed with the health the checker gives them", async () => {
    await openDashboard(() => Response.json(answer))

    expect(rows()).toEqual([
      "unhealthy orders UNREACHABLE 1ms 1s ago",
      "unknown search PENDING - -",
      "healthy inventory FAIL 503 5ms 1s ago",
    ])
    expect(screen.queryByRole("alert")).toBeNull()
    expect(pageText()).not.toContain("Loading")
  })

  test("are asked for with one bare read", async () => {
    const requests: Request[] = []
    await openDashboard((request) => {
      requests.push(request)
      return Response.json(answer)
    })

    expect(requests.map(({ method, url }) => `${method} ${url}`)).toEqual([
      "GET http://checker.test:9091/targets",
    ])
    expect(requests[0].body).toBeNull()
  })

  test("appear when a slow answer arrives", async () => {
    await openDashboard(async () => {
      await wait(4000)
      return Response.json(answer)
    })
    await advance(3999)
    expectLoading()

    await advance(1)
    expect(rows()).toHaveLength(3)
  })

  test("appear when the answer comes in many parts", async () => {
    const targets = Array.from({ length: 500 }, (_, index) => ({
      name: `target-${index}`,
      health: "healthy",
      result: "OK",
      status: 200,
      duration_ms: 3,
      failed_in_a_row: 0,
      probed_at: "2026-12-28T14:02:08Z",
    }))
    const bytes = encoder.encode(JSON.stringify({ ...answer, targets }))
    let sent = 0
    await openDashboard(
      () =>
        new Response(
          new ReadableStream({
            pull(controller) {
              controller.enqueue(bytes.slice(sent, sent + 100))
              sent += 100
              if (sent >= bytes.length) {
                controller.close()
              }
            },
          })
        )
    )
    await advance(0)

    expect(rows()).toHaveLength(500)
    expect(rows()).toContain("healthy target-499 OK 200 3ms 1s ago")
  })

  test("have names that are shown as text, not as markup", async () => {
    const name = "<img src=x onerror=alert(1)>"
    await openDashboard(() =>
      Response.json({
        ...answer,
        targets: [{ ...answer.targets[0], name }],
      })
    )

    expect(rows()).toEqual([`unhealthy ${name} UNREACHABLE 1ms 1s ago`])
    expect(document.querySelector("img")).toBeNull()
  })
})

describe("a checker that takes too long", () => {
  const tooSlow = {
    "never answers": never,
    "stops halfway through its answer": () =>
      new Response(
        new ReadableStream({
          start(controller) {
            controller.enqueue(encoder.encode('{"targets":['))
          },
        })
      ),
    "starts its answer after four seconds and then stops": async () => {
      await wait(4000)
      return new Response(new ReadableStream({}))
    },
    "sends a byte every second": () =>
      new Response(
        new ReadableStream({
          async pull(controller) {
            await wait(1000)
            controller.enqueue(encoder.encode(" "))
          },
        })
      ),
  }

  test.each(Object.entries(tooSlow))(
    "and %s is unreachable after five seconds",
    async (_, checker) => {
      const fakeChecker = vi.fn(checker)
      await openDashboard(fakeChecker)
      expectLoading()

      await advance(4999)
      expectLoading()

      await advance(1)
      expectUnreachable()
      expect(fakeChecker).toHaveBeenCalledTimes(3)
    }
  )

  test("stays unreachable when its answer arrives after all", async () => {
    await openDashboard(async () => {
      await wait(5001)
      return Response.json(answer)
    })
    await advance(5000)
    expectUnreachable()

    await advance(10_000)
    expectUnreachable()
  })
})

describe("a checker that gives no usable answer", () => {
  const unusable: Record<string, () => Response> = {
    "refuses the connection": () => {
      throw new TypeError("fetch failed: connect http://checker.test:9091")
    },
    "answers 503 with targets": () => Response.json(answer, { status: 503 }),
    "answers 500": () => new Response("http://checker.test:9091 broke", { status: 500 }),
    "answers 404": () => new Response("404 page not found", { status: 404 }),
    "answers 201 with targets": () => Response.json(answer, { status: 201 }),
    "answers 204": () => new Response(null, { status: 204 }),
    "answers with a web page": () => new Response("<!doctype html><p>hello"),
    "answers with nothing": () => new Response(""),
    "answers null": () => Response.json(null),
    "answers with an empty object": () => Response.json({}),
    "answers with null targets": () => Response.json({ ...answer, targets: null }),
    "answers with targets that are no list": () =>
      Response.json({ ...answer, targets: { orders: "healthy" } }),
    "cuts its answer short": () => new Response(JSON.stringify(answer).slice(0, -5)),
    "breaks off its answer": () =>
      new Response(
        new ReadableStream({
          pull(controller) {
            controller.error(new TypeError("terminated"))
          },
        })
      ),
  }

  test.each(Object.entries(unusable))(
    "because it %s is shown as unreachable",
    async (_, checker) => {
      const fakeChecker = vi.fn(checker)
      await openDashboard(fakeChecker)

      expectUnreachable()
      expect(document.documentElement.outerHTML).not.toContain("checker.test")
      expect(fakeChecker).toHaveBeenCalledOnce()
    }
  )
})

describe("a Node server that gives no usable answer", () => {
  const unusable: Record<string, () => Response> = {
    "is gone": () => {
      throw new TypeError("Failed to fetch")
    },
    "answers 500 with targets": () => Response.json(answer, { status: 500 }),
  }

  test.each(Object.entries(unusable))(
    "because it %s looks like a checker that is gone",
    async (_, answerPage) => {
      vi.useFakeTimers()
      const fetch = vi.fn(async () => answerPage())
      vi.stubGlobal("fetch", fetch)
      render(<App />)
      await advance(0)

      expectUnreachable()
      expect(fetch).toHaveBeenCalledOnce()
    }
  )
})

test("the browser's cache never holds back a request for the targets", async () => {
  vi.useFakeTimers()
  const fetch = vi.fn(async () => Response.json(answer))
  vi.stubGlobal("fetch", fetch)
  render(<App />)
  await advance(2000)

  expect(fetch).toHaveBeenCalledTimes(2)
  for (const call of fetch.mock.calls) {
    expect(call).toEqual([
      "/api/targets",
      expect.objectContaining({ cache: "no-store" }),
    ])
  }
})

test("index.html starts the page with the targets", async () => {
  vi.useFakeTimers()
  vi.stubGlobal("fetch", async () => Response.json(answer))
  const html = await readFile(
    path.join(import.meta.dirname, "../index.html"),
    "utf8"
  )
  const { body } = new DOMParser().parseFromString(html, "text/html")
  const entry = body.querySelector("script")?.getAttribute("src")
  document.body.replaceChildren(...body.children)
  onTestFinished(() => document.body.replaceChildren())

  expect(entry).toBe("/src/main.tsx")
  await act(() => import("../src/main"))
  await advance(0)

  expect(rows()).toHaveLength(3)
})
