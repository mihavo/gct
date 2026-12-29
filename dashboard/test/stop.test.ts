import { describe, expect, test } from "vitest"
import {
  ask,
  copyDashboard,
  hasExited,
  openConnection,
  openLines,
  startProgram,
} from "./running-server"

const { start } = copyDashboard()

const limit = 6000
const slack = 2500

type Dashboard = Awaited<ReturnType<typeof startWithStream>>

async function startWithStream(answers = true) {
  const tailer = await startProgram((_, response) => {
    if (answers) {
      response.writeHead(200)
      response.write("some lines")
    }
  })
  const dashboard = await start({ TAILER_URL: tailer.url })
  return { tailer, ...dashboard }
}

async function openAndRead({ port }: Dashboard) {
  const browser = await openLines(port)
  await browser.gets(10)
}

async function openAndNeverRead({ port, tailer }: Dashboard) {
  const browser = await openLines(port)
  browser.response.pause()
  const piece = Buffer.alloc(1_000_000)
  const [{ response }] = tailer.asked
  const fill = () => {
    while (response.write(piece)) {}
  }
  response.on("drain", fill)
  fill()
}

async function openWithoutAnswer({ port, tailer }: Dashboard) {
  await openConnection(
    port,
    "GET /api/lines HTTP/1.1\r\nHost: dashboard\r\n\r\n"
  )
  await tailer.turn(1)
}

describe("a stop with a stream open", () => {
  test(
    "takes no longer than 6 seconds, whether the browser reads it or not",
    { timeout: 20_000 },
    async () => {
      const dashboards = [
        await startWithStream(),
        await startWithStream(),
        await startWithStream(false),
      ]
      await openAndRead(dashboards[0])
      await openAndNeverRead(dashboards[1])
      await openWithoutAnswer(dashboards[2])

      const stopped = performance.now()
      const stops = dashboards.map(async ({ child, closed, tailer }) => {
        child.kill("SIGTERM")
        await closed
        const time = performance.now() - stopped
        await tailer.asked[0].closed
        return time
      })
      const times = await Promise.all(stops)

      expect(Math.max(...times)).toBeLessThan(limit + slack)
      expect(dashboards.map(({ child }) => child.exitCode)).toEqual([0, 0, 0])
      expect(dashboards.map(({ output }) => output.stderr)).toEqual(["", "", ""])
    }
  )

  test.each(["browser", "tailer"])(
    "is over as soon as the %s ends it",
    { timeout: 5000 },
    async (who) => {
      const { tailer, port, child, closed } = await startWithStream()
      const browser = await openLines(port)
      await browser.gets(10)

      child.kill("SIGINT")
      const isListening = () =>
        ask(port, "/").then(
          () => true,
          () => false
        )
      while (await isListening()) {}
      expect(hasExited(child)).toBe(false)
      if (who === "browser") {
        browser.leave()
      } else {
        tailer.asked[0].response.end()
      }

      await closed
      expect(child.exitCode).toBe(0)
    }
  )
})
