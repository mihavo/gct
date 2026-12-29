import { createHash } from "node:crypto"
import { once } from "node:events"
import { Agent } from "node:http"
import { describe, expect, onTestFinished, test } from "vitest"
import {
  ask,
  copyDashboard,
  openConnection,
  openLines,
  startProgram,
  type Asked,
} from "./running-server"

const { start } = copyDashboard()

const beforeTheLimit = { timeout: 4500 }
const lines = 'event: hello\ndata: {"run": "0198f3c2"}\n\n'

async function startWithTailer(answer?: Parameters<typeof startProgram>[0]) {
  const tailer = await startProgram(answer)
  const checker = await startProgram((_, response) => response.end("{}"))
  const dashboard = await start({
    CHECKER_URL: checker.url,
    TAILER_URL: tailer.url,
  })
  return { tailer, checker, ...dashboard }
}

function begin({ response }: Asked) {
  response.writeHead(200, { "Content-Type": "text/event-stream" })
  response.flushHeaders()
}

async function openStream() {
  const dashboard = await startWithTailer()
  const opening = openLines(dashboard.port)
  const asked = await dashboard.tailer.turn(1)
  begin(asked)
  return { ...dashboard, asked, browser: await opening }
}

describe("the stream of lines", () => {
  test("starts before the first line", async () => {
    const { browser } = await openStream()

    expect(browser.response.statusCode).toBe(200)
    expect(browser.response.headers).toMatchObject({
      "content-type": "text/event-stream",
      "cache-control": "no-store",
    })
    expect(browser.received()).toHaveLength(0)
  })

  test("brings each piece before the next one is sent", async () => {
    const { asked, browser } = await openStream()
    const bee = Buffer.from("\ud83d\udc1d")
    const pieces = [
      Buffer.from(lines),
      Buffer.from("d"),
      Buffer.from("ata: "),
      bee.subarray(0, 1),
      bee.subarray(1, 3),
      bee.subarray(3),
      Buffer.from([0xff, 0x00, 0xc3]),
      Buffer.from("\n\n"),
      Buffer.alloc(3_000_000, "large "),
      Buffer.from("\r\n"),
    ]

    let sent = Buffer.alloc(0)
    for (const piece of pieces) {
      asked.response.write(piece)
      sent = Buffer.concat([sent, piece])
      const received = await browser.gets(sent.length)
      expect(received.equals(sent)).toBe(true)
    }
  })

  test("ends for the browser when the tailer ends it", async () => {
    const { asked, browser, output } = await openStream()

    asked.response.end(lines)

    await browser.closed
    expect(browser.received().toString()).toBe(lines)
    expect(output.stderr).toBe("")
  })

  test("ends for the browser when the tailer breaks it off", async () => {
    const { asked, browser, tailer, port, output } = await openStream()
    asked.response.write(lines)
    await browser.gets(lines.length)

    asked.response.destroy()

    await browser.closed
    expect(browser.received().toString()).toBe(lines)
    expect(output.stderr).toBe("")

    const again = openLines(port)
    begin(await tailer.turn(2))
    expect((await again).response.statusCode).toBe(200)
  })

  test.each([500, 302])(
    "is closed when the tailer answers %i and goes on sending",
    beforeTheLimit,
    async (status) => {
      const { tailer, port } = await startWithTailer((_, response) => {
        response.writeHead(status, { Location: "/targets" })
        response.write("127.0.0.1")
      })

      const answer = await ask(port, "/api/lines")

      expect(answer.status).toBe(502)
      expect(answer.raw).not.toContain("127.0.0.1")
      await tailer.asked[0].closed
      expect(tailer.urls()).toEqual(["/lines"])
    }
  )
})

describe("a browser that leaves closes the tailer's stream at once", () => {
  test("before the tailer has answered", beforeTheLimit, async () => {
    const { tailer, port, output } = await startWithTailer()
    const { socket } = await openConnection(
      port,
      "GET /api/lines HTTP/1.1\r\nHost: dashboard\r\n\r\n"
    )
    const asked = await tailer.turn(1)
    expect(asked.isClosed()).toBe(false)

    socket.destroy()

    await asked.closed
    expect(output.stderr).toBe("")
  })

  test("before the first line", async () => {
    const { asked, browser } = await openStream()
    expect(asked.isClosed()).toBe(false)

    browser.leave()

    await asked.closed
  })

  test("in the middle of a line", async () => {
    const { asked, browser, output } = await openStream()
    asked.response.write(lines.slice(0, 20))
    await browser.gets(20)
    expect(asked.isClosed()).toBe(false)

    browser.leave()

    await asked.closed
    expect(output.stderr).toBe("")
  })

  test("while it takes nothing", async () => {
    const { asked, browser } = await openStream()
    browser.response.pause()
    const piece = Buffer.alloc(1_000_000)
    while (asked.response.write(piece)) {}
    const fill = () => {
      while (!asked.isClosed() && asked.response.write(piece)) {}
    }
    asked.response.on("drain", fill)

    browser.leave()

    await asked.closed
  })

  test("again and again, in the instant the tailer answers", async () => {
    const { tailer, port, output } = await startWithTailer((_, response) => {
      response.writeHead(200)
      response.write(lines)
    })

    for (let turn = 1; turn <= 30; turn++) {
      const { socket } = await openConnection(
        port,
        "GET /api/lines HTTP/1.1\r\nHost: dashboard\r\n\r\n"
      )
      const asked = await tailer.turn(turn)
      socket.destroy()
      await asked.closed
    }
    expect(output.stderr).toBe("")
  })

  test("but HEAD doesn't have to leave for it", async () => {
    const agent = new Agent({ keepAlive: true })
    onTestFinished(() => agent.destroy())
    const { tailer, port } = await startWithTailer((_, response) => {
      response.writeHead(200)
      response.write(lines)
    })

    const { status, body } = await ask(port, "/api/lines", {
      method: "HEAD",
      agent,
    })

    expect(status).toBe(200)
    expect(body).toBe("")
    await tailer.asked[0].closed
  })
})

test("many streams each get their own lines and end on their own", async () => {
  const { tailer, port, output } = await startWithTailer()
  const count = 40
  const opening = Array.from({ length: count }, (_, index) =>
    openLines(port).then((browser) => ({ browser, index }))
  )
  const all = await tailer.turn(count).then(() => tailer.asked)
  all.forEach((asked, index) => {
    begin(asked)
    asked.response.write(`${String(index).padStart(3, "0")};`)
  })
  const browsers = await Promise.all(opening)
  const pairs = await Promise.all(
    browsers.map(async ({ browser }) => ({
      browser,
      asked: all[Number((await browser.gets(4)).toString().slice(0, 3))],
    }))
  )
  expect(new Set(pairs.map(({ asked }) => asked)).size).toBe(count)

  const leaving = pairs.filter((_, index) => index % 2 === 0)
  const staying = pairs.filter((_, index) => index % 2 === 1)
  leaving.forEach(({ browser }) => browser.leave())
  await Promise.all(leaving.map(({ asked }) => asked.closed))
  expect(staying.filter(({ asked }) => asked.isClosed())).toEqual([])
  expect((await ask(port, "/api/targets")).status).toBe(200)

  for (const { browser, asked } of staying) {
    const own = `still ${all.indexOf(asked)}`
    asked.response.write(own)
    expect((await browser.gets(4 + own.length)).toString()).toMatch(
      new RegExp(`^\\d{3};${own}$`)
    )
  }
  staying.forEach(({ browser }) => browser.leave())
  await Promise.all(staying.map(({ asked }) => asked.closed))
  expect(output.stderr).toBe("")
})

test(
  "a browser that takes nothing holds back the tailer and misses nothing later",
  { timeout: 20_000 },
  async () => {
    const { asked, browser, port } = await openStream()
    browser.response.pause()
    const total = 96
    const sentHash = createHash("sha256")
    let sent = 0
    let isDone = false
    async function sendAll() {
      for (let index = 0; index < total; index++) {
        const piece = Buffer.alloc(1_000_000, `${index} `)
        sentHash.update(piece)
        const goesOn = asked.response.write(piece)
        sent++
        if (!goesOn) {
          await once(asked.response, "drain")
        }
      }
      asked.response.end()
      isDone = true
    }
    const sending = sendAll()

    let unchanged = 0
    while (unchanged < 30 && !isDone) {
      const before = sent
      await ask(port, "/")
      unchanged = sent === before ? unchanged + 1 : 0
    }
    expect(isDone).toBe(false)
    expect(sent).toBeLessThan(total / 2)

    browser.response.resume()
    await sending
    await browser.closed
    const receivedHash = createHash("sha256").update(browser.received())
    expect(browser.received()).toHaveLength(total * 1_000_000)
    expect(receivedHash.digest("hex")).toBe(sentHash.digest("hex"))
  }
)
