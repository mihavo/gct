import { cleanup, screen } from "@testing-library/react"
import { describe, expect, test, vi } from "vitest"
import {
  advance,
  followLink,
  goBack,
  goForward,
  holdAnswers,
  holdStreams,
  openDashboardAt,
  openPage,
} from "./dashboard"
import { reply } from "./reading"

vi.mock("@/gate/page", () => import("./stand-ins"))
vi.mock("@/tailer/page", () => import("./stand-ins"))

const checker = () => reply()
const gate = () => new Response("3 routes")

function setUpPages() {
  return Array.from(
    document.head.querySelectorAll<HTMLMetaElement>(
      "meta[name='set-up-pages']"
    ),
    ({ content }) => content
  )
}

async function read(response: Response) {
  const reader = response.body!.getReader()
  const decoder = new TextDecoder()
  return {
    reader,
    piece: async () => {
      const { done, value } = await reader.read()
      return done ? undefined : decoder.decode(value)
    },
  }
}

describe("the test helper's browser", () => {
  test("starts each test without the history of the one before", async () => {
    for (let time = 0; time < 2; time++) {
      await openDashboardAt("/gate", { checker, gate })
      await expect(goForward()).rejects.toThrow("no page in that direction")
      await openPage("Checker")
      await goBack()
      expect(window.location.pathname).toBe("/gate")
      await expect(goBack()).rejects.toThrow("no page in that direction")
      cleanup()
    }
  })

  test("knows only the pages that this test has set up", async () => {
    await openDashboardAt("/", { checker, gate })
    expect(setUpPages()).toEqual(["checker gate"])
    cleanup()
    await openDashboardAt("/", { checker })
    expect(setUpPages()).toEqual(["checker"])
  })

  test("can't open an address that the server doesn't have", async () => {
    await expect(openDashboardAt("/issuer", { checker })).rejects.toThrow("404")
  })

  test("gets a 404 for a program that isn't set up", async () => {
    await openDashboardAt("/", { checker })

    expect((await fetch("/api/routes")).status).toBe(404)
    expect((await fetch("/api/lines")).status).toBe(404)
  })
})

describe("the test helper's stream", () => {
  async function open() {
    const tailer = holdStreams()
    const page = await openDashboardAt("/", { checker, tailer: tailer.program })
    const leaving = new AbortController()
    const response = await fetch("/api/lines?after=run-7&x=1", {
      signal: leaving.signal,
      headers: { "Last-Event-ID": "run-1" },
    })
    return { ...page, tailer, stream: tailer.streams[0], leaving, response }
  }

  test("is the one that the Node server asks for", async () => {
    const { stream, response, leaving } = await open()

    const { url, method, headers } = stream.request
    expect(`${method} ${url}`).toBe(
      "GET http://tailer.test:9093/lines?after=run-7"
    )
    expect(headers.has("last-event-id")).toBe(false)
    expect(response.status).toBe(200)
    expect(response.headers.get("content-type")).toBe("text/event-stream")
    leaving.abort()
  })

  test("brings each piece as it is sent, and then its end", async () => {
    const { stream, response, openRequests } = await open()
    const { reader, piece } = await read(response)

    for (const text of ["event: hello\n", "d", "ata: {}\n\n"]) {
      stream.send(text)
      expect(await piece()).toBe(text)
    }
    const bee = new TextEncoder().encode("\ud83d\udc1d")
    stream.send(bee.slice(0, 2))
    expect((await reader.read()).value).toEqual(bee.slice(0, 2))
    expect(openRequests()).toBe(1)

    stream.end()
    expect(await piece()).toBeUndefined()
    expect(stream.isOpen()).toBe(false)
    expect(openRequests()).toBe(0)
  })

  test("ends for the page like a real one when the tailer breaks it off", async () => {
    const { stream, response, openRequests } = await open()
    const { piece } = await read(response)
    stream.send("one")
    expect(await piece()).toBe("one")

    stream.breakOff()

    expect(await piece()).toBeUndefined()
    expect(openRequests()).toBe(0)
  })

  test("breaks for the page when the Node server stops", async () => {
    const { stream, response, stopServer, openRequests } = await open()
    const { piece } = await read(response)

    stopServer()

    await expect(piece()).rejects.toThrow("network error")
    await advance(0)
    expect(stream.isOpen()).toBe(false)
    expect(openRequests()).toBe(0)
  })

  test.each(["ends the request", "cancels the answer"])(
    "is open until the page %s",
    async (how) => {
      const { tailer, stream, response, leaving, openRequests } = await open()
      await advance(3_600_000)
      expect(tailer.openStreams()).toEqual([stream])
      expect(openRequests()).toBe(1)

      if (how === "ends the request") {
        leaving.abort()
      } else {
        await response.body!.cancel()
      }
      await advance(0)

      expect(tailer.openStreams()).toEqual([])
      expect(openRequests()).toBe(0)
      stream.send("to nobody")
      stream.end()
    }
  )

  test("is given up when the page leaves before it starts", async () => {
    const held = holdAnswers()
    const { openRequests } = await openDashboardAt("/tailer", {
      checker,
      tailer: held.program,
    })
    expect(openRequests()).toBe(1)
    await openPage("Checker")
    expect(openRequests()).toBe(0)

    const late = holdStreams()
    held.requests[0].resolve(late.program(held.requests[0].request))
    await advance(0)
    expect(late.openStreams()).toEqual([])
  })
})

test("the test helper keeps the programs apart", async () => {
  const asked: string[] = []
  const note = (name: string, answer: () => Response) => (request: Request) => {
    asked.push(`${name} ${request.method} ${request.url}`)
    return answer()
  }
  await openDashboardAt("/", {
    checker: note("checker", checker),
    gate: note("gate", gate),
    tailer: note("tailer", () => new Response("")),
  })
  await followLink("/gate")
  await followLink("/tailer")
  screen.getByText("(end)")

  expect(asked).toEqual([
    "checker GET http://checker.test:9091/targets",
    "gate GET http://gate.test:9092/routes",
    "tailer GET http://tailer.test:9093/lines",
  ])
})
