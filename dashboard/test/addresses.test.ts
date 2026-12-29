import { rename } from "node:fs/promises"
import { describe, expect, onTestFinished, test } from "vitest"
import { ask, copyDashboard, startProgram } from "./running-server"

const { copy, start } = copyDashboard()

const pageAddresses = ["/", "/checker", "/gate", "/tailer"]

function setUpPages(html: string) {
  const metas = new DOMParser()
    .parseFromString(html, "text/html")
    .querySelectorAll<HTMLMetaElement>("meta[name='set-up-pages']")
  expect(metas).toHaveLength(1)
  return metas[0].content.split(" ").filter((page) => page !== "checker")
}

async function startWithPrograms() {
  const program = await startProgram((_, response) => response.end("{}"))
  const dashboard = await start({
    CHECKER_URL: program.url,
    GATE_URL: program.url,
    TAILER_URL: program.url,
  })
  return { program, ...dashboard }
}

describe("a page's address", () => {
  test("answers with the page, also with parameters, and asks no program", async () => {
    const { program, port } = await startWithPrograms()
    const { body: page } = await ask(port, "/")
    expect(page).toContain('<div id="root"></div>')

    for (const address of pageAddresses) {
      for (const target of [
        address,
        `${address}?target=orders`,
        `${address}?`,
        `${address}?next=/nowhere&target=%2e%2e%2f`,
      ]) {
        const { status, headers, body } = await ask(port, target)
        expect.soft(status, target).toBe(200)
        expect.soft(headers["content-type"], target).toMatch(/^text\/html\b/)
        expect.soft(body, target).toBe(page)
      }
    }
    expect(program.asked).toEqual([])
  })

  test("can be asked for with HEAD", async () => {
    const { port } = await startWithPrograms()

    for (const address of pageAddresses) {
      const { status, body } = await ask(port, address, { method: "HEAD" })
      expect.soft(status, address).toBe(200)
      expect.soft(body, address).toBe("")
    }
  })

  test.each(["POST", "PUT", "PATCH", "DELETE", "OPTIONS"])(
    "takes no %s",
    async (method) => {
      const { program, port } = await startWithPrograms()

      for (const address of pageAddresses) {
        const { status } = await ask(port, address, { method, body: "{}" })
        expect.soft(status, address).toBe(404)
      }
      expect(program.asked).toEqual([])
    }
  )

  test("isn't kept by the browser without asking again", async () => {
    const { port } = await startWithPrograms()

    for (const address of pageAddresses) {
      const { headers } = await ask(port, address)
      expect
        .soft(headers["cache-control"], address)
        .toMatch(/\bno-(cache|store)\b/)
    }
  })
})

test("any other address that isn't a file is a 404", async () => {
  const { program, port } = await startWithPrograms()

  for (const target of [
    "/checker/",
    "/gate/",
    "/tailer/",
    "/Checker",
    "/GATE",
    "/tailer.html",
    "/checker.html",
    "/checker/orders",
    "/gate/tailer",
    "/checkers",
    "/chec",
    "/issuer",
    "/targets",
    "/routes",
    "/lines",
    "//checker",
    "//gate",
    "/checker//",
    "/%2fgate",
    "/gate%2f",
    "/gate%20",
    "/gate%00",
    "/gate%3ftarget=orders",
    "/gate;x",
    "/gate,tailer",
    "/%67ate%2f",
    "/%ff",
    "/api",
    "/assets/missing.js",
    "/src/main.tsx",
    "/index",
  ]) {
    const { status, body } = await ask(port, target)
    expect.soft(status, target).toBe(404)
    expect.soft(body, target).not.toContain("<div")
  }
  expect(program.asked).toEqual([])
})

test("without a build no address answers with a page, and the server goes on", async () => {
  const { port, output } = await startWithPrograms()
  await rename(copy.dist, `${copy.dist}-away`)
  onTestFinished(() => rename(`${copy.dist}-away`, copy.dist))

  for (const address of pageAddresses) {
    expect.soft((await ask(port, address)).status, address).toBe(404)
  }
  expect((await ask(port, "/api/targets")).status).toBe(200)
  expect(output.stderr).toBe("")
})

describe("the page says which pages are set up", () => {
  const url = "http://127.0.0.1:1"

  test.each([
    { gate: undefined, tailer: undefined, setUp: [] },
    { gate: "", tailer: "", setUp: [] },
    { gate: url, tailer: undefined, setUp: ["gate"] },
    { gate: undefined, tailer: url, setUp: ["tailer"] },
    { gate: url, tailer: "", setUp: ["gate"] },
    { gate: url, tailer: url, setUp: ["gate", "tailer"] },
  ])(
    "with GATE_URL $gate and TAILER_URL $tailer",
    async ({ gate, tailer, setUp }) => {
      const { port } = await start({ GATE_URL: gate, TAILER_URL: tailer })

      for (const address of [...pageAddresses, "/index.html"]) {
        const { body } = await ask(port, address)
        expect.soft(setUpPages(body).toSorted(), address).toEqual(setUp)
        expect.soft(body, address).not.toContain("127.0.0.1")
      }
    }
  )
})
