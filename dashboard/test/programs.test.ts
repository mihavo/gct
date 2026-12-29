import type { RequestListener } from "node:http"
import { describe, expect, test } from "vitest"
import { ask, copyDashboard, startProgram } from "./running-server"

const { run, start } = copyDashboard()

const programs = {
  gate: {
    variable: "GATE_URL",
    read: "/api/routes",
    asks: "/routes",
    type: "application/json",
  },
  tailer: {
    variable: "TAILER_URL",
    read: "/api/lines",
    asks: "/lines",
    type: "text/event-stream",
  },
} as const

type Name = keyof typeof programs

const names = Object.keys(programs) as Name[]
const answer = '{"some":"answer \u00e9"}'

async function startFor(name: Name, listener: RequestListener) {
  const program = await startProgram(listener)
  const others = await startProgram((_, response) => response.end("{}"))
  const dashboard = await start({
    CHECKER_URL: others.url,
    GATE_URL: others.url,
    TAILER_URL: others.url,
    [programs[name].variable]: program.url,
  })
  return { program, others, ...dashboard }
}

const fromBrowser = {
  Authorization: "Bearer browser-token",
  Cookie: "session=browser-cookie",
  "X-Api-Key": "browser-key",
  "X-Forwarded-For": "203.0.113.7",
  "X-HTTP-Method-Override": "DELETE",
  "User-Agent": "browser-agent",
  "Accept-Language": "el",
  "If-None-Match": '"browser-tag"',
  "Last-Event-ID": "browser-1",
  Range: "bytes=0-1",
  Referer: "http://browser.test/",
  Host: "elsewhere.test",
}

describe.each(names)("the read of the %s", (name) => {
  const { read, asks, type } = programs[name]

  test("passes on nothing from the browser's request", async () => {
    const { program, others, port } = await startFor(name, (_, response) => {
      response.end(answer)
    })

    const { status, headers, body } = await ask(
      port,
      `${read}?target=orders&url=http://elsewhere.test/health&run=1`,
      { headers: fromBrowser, body: "browser-body" }
    )

    expect(status).toBe(200)
    expect(body).toBe(answer)
    expect(headers["content-type"]).toBe(type)
    expect(program.asked).toHaveLength(1)
    expect(others.asked).toEqual([])
    const [{ request }] = program.asked
    expect(`${request.method} ${request.url}`).toBe(`GET ${asks}`)
    expect(request.headers.host).toBe(`127.0.0.1:${program.port}`)
    expect(JSON.stringify(request.headers)).not.toMatch(
      /browser|elsewhere|203\.0\.113|DELETE|"el"|bytes=/
    )
    expect(request.headers).not.toHaveProperty("content-length")
    expect(request.headers).not.toHaveProperty("transfer-encoding")
  })

  test("passes on nothing but the body of the answer", async () => {
    const { program, port } = await startFor(name, (_, response) => {
      response.setHeader("Set-Cookie", "session=program")
      response.setHeader("Cache-Control", "public, max-age=3600")
      response.setHeader("Content-Type", "text/html")
      response.setHeader("ETag", '"program-tag"')
      response.setHeader("Server", "program-server")
      response.end(answer)
    })

    const { headers, raw } = await ask(port, read)

    expect(headers["content-type"]).toBe(type)
    expect(headers["cache-control"]).toBe("no-store")
    expect(raw).not.toMatch(/program-|session=/)
    expect(raw).not.toContain(String(program.port))
  })

  test("asks the program again every time", async () => {
    let count = 0
    const { port } = await startFor(name, (_, response) => {
      response.setHeader("Cache-Control", "public, max-age=3600")
      response.end(String(++count))
    })

    for (const expected of ["1", "2", "3"]) {
      expect((await ask(port, read)).body).toBe(expected)
    }
  })

  test("is the only way to it", async () => {
    const { program, others, port } = await startFor(name, (_, response) => {
      response.end(answer)
    })

    for (const target of [
      asks,
      `${read}/`,
      `${read}/orders`,
      `${read}x`,
      `${read}%2f..`,
      `${read}%3fafter=1`,
      read.toUpperCase(),
      `/${read}`,
      `${read}/..%2fhealth`,
      "/api/health",
      "/api/tokens",
      `http://127.0.0.1:${program.port}${asks}`,
      `http://127.0.0.1:${program.port}/health`,
    ]) {
      expect.soft((await ask(port, target)).status, target).toBe(404)
    }
    for (const method of ["POST", "PUT", "PATCH", "DELETE", "OPTIONS"]) {
      const { status } = await ask(port, read, {
        method,
        headers: { "X-HTTP-Method-Override": "GET" },
        body: "{}",
      })
      expect.soft(status, method).toBe(404)
    }
    expect(program.asked).toEqual([])
    expect(others.asked).toEqual([])
  })

  test.each(["missing", "empty"])(
    "doesn't exist when its variable is %s",
    async (how) => {
      const others = await startProgram((_, response) => response.end("{}"))
      const { port } = await start({
        CHECKER_URL: others.url,
        GATE_URL: others.url,
        TAILER_URL: others.url,
        [programs[name].variable]: how === "empty" ? "" : undefined,
      })

      expect((await ask(port, read)).status).toBe(404)
      expect(others.asked).toEqual([])
      expect((await ask(port, "/api/targets")).status).toBe(200)
      expect(others.urls()).toEqual(["/targets"])
    }
  )

  const broken: Record<string, RequestListener> = {
    "answers 500": (_, response) => {
      response.writeHead(500)
      response.end("127.0.0.1 broke")
    },
    "answers 201": (_, response) => {
      response.writeHead(201)
      response.end(answer)
    },
    "answers 204": (_, response) => {
      response.writeHead(204)
      response.end()
    },
    "redirects inside": ({ url }, response) => {
      if (url === asks) {
        response.writeHead(302, { Location: "/elsewhere" })
      }
      response.end(answer)
    },
    "redirects for good": ({ url }, response) => {
      if (url === asks) {
        response.writeHead(308, { Location: "/targets" })
      }
      response.end(answer)
    },
    "hangs up": (_, response) => {
      response.destroy()
    },
    "doesn't speak HTTP": (_, response) => {
      response.socket?.end("127.0.0.1 says hello\r\n\r\n")
    },
  }

  test.each(Object.entries(broken))(
    "gives a 502 without its address when it %s",
    async (_, listener) => {
      const { program, port, output } = await startFor(name, listener)

      const { status, headers, body, raw } = await ask(port, read)

      expect(status).toBe(502)
      expect(JSON.parse(body)).toEqual({ error: `can't reach the ${name}` })
      expect(headers["cache-control"]).toBe("no-store")
      expect(headers).not.toHaveProperty("location")
      expect(raw).not.toMatch(/127\.0\.0\.1|elsewhere/)
      expect(raw).not.toContain(String(program.port))
      expect(program.urls()).toEqual([asks])
      expect((await ask(port, "/api/targets")).status).toBe(200)
      expect(output.stderr).toBe("")
    }
  )
})

describe("the position to continue from", () => {
  const positions = {
    "a usual one": "0198f3c2-4712",
    "another parameter": "0198f3c2-1&source=gate",
    "a fragment": "0198f3c2-1#x",
    "line breaks": "1\r\nX-Injected: yes\r\n\r\nGET /other HTTP/1.1",
    "a full address": "http://elsewhere.test/lines?a=b",
    "a path": "/../../targets",
    "a plus and a space": "a+b c",
    "a percent sign": "100%25",
    "other letters": "\u03b3\u03c1\u03b1\u03bc\u03bc\u03ae \ud83d\udc1d",
    "a long one": "7".repeat(4000),
  }

  test.each(Object.entries(positions))(
    "reaches the tailer unchanged with %s",
    async (_, position) => {
      const { program, others, port } = await startFor("tailer", (_, response) =>
        response.end()
      )

      const { status } = await ask(
        port,
        `/api/lines?source=gate&after=${encodeURIComponent(position)}&After=x&after[]=y`
      )

      expect(status).toBe(200)
      expect(program.asked).toHaveLength(1)
      const { url, headers } = program.asked[0].request
      const { pathname, searchParams, hash } = new URL(url!, program.url)
      expect(pathname).toBe("/lines")
      expect([...searchParams]).toEqual([["after", position]])
      expect(hash).toBe("")
      expect(headers).not.toHaveProperty("x-injected")
      expect(others.asked).toEqual([])
    }
  )

  test.each([
    "after=a-1&after=b-2",
    "after=",
    "after",
    "after=%",
    "after=%ff",
    "after=%00",
    "&&after=a&=&",
    "a%66ter=a",
  ])("brings nothing else along when it is sent as ?%s", async (query) => {
    const { program, port } = await startFor("tailer", (_, response) =>
      response.end()
    )

    expect((await ask(port, `/api/lines?${query}&x=1`)).status).toBe(200)

    const { pathname, searchParams } = new URL(
      program.urls()[0]!,
      program.url
    )
    expect(pathname).toBe("/lines")
    expect([...searchParams.keys()].join()).toMatch(/^(after)?$/)
  })

  test("is never passed on to the checker or the gate", async () => {
    const program = await startProgram((_, response) => response.end("{}"))
    const { port } = await start({
      CHECKER_URL: program.url,
      GATE_URL: program.url,
    })

    await ask(port, "/api/targets?after=a-1")
    await ask(port, "/api/routes?after=a-1")

    expect(program.urls()).toEqual(["/targets", "/routes"])
  })
})

describe.each(names)("the address of the %s", (name) => {
  const { variable, read, asks } = programs[name]

  test.each([
    ["blank", " "],
    ["without http", "localhost:9092"],
    ["only a host", "gate"],
    ["another protocol", "ftp://gate:9092"],
    ["a file", "file:///etc/passwd"],
    ["with a path", "http://gate:9092/routes"],
    ["with two slashes", "http://gate:9092//"],
    ["with a query", "http://gate:9092?a=b"],
    ["with an empty query", "http://gate:9092?"],
    ["with a fragment", "http://gate:9092#a"],
    ["with a password", "http://user:s3cret@gate:9092"],
    ["with only a user", "http://user@gate:9092"],
    ["with an impossible port", "http://gate:99999"],
    ["without a host", "http://"],
  ])("stops the start when it is %s", async (_, value) => {
    const { child, output, closed } = run({ [variable]: value })
    await closed

    expect(child.exitCode).toBe(1)
    expect(output.stdout).toBe("")
    expect(output.stderr).toMatch(
      new RegExp(`^dashboard can't start: ${variable} [^\\n]+\\n$`)
    )
    expect(output.stderr).not.toContain("s3cret")
  })

  test("can end with a slash and have capitals", async () => {
    const program = await startProgram((_, response) => response.end("{}"))
    const { port } = await start({
      [variable]: `HTTP://127.0.0.1:${program.port}/`,
    })

    expect((await ask(port, read)).status).toBe(200)
    expect(program.urls()).toEqual([asks])
  })

  test("can use https", async () => {
    const { port } = await start({ [variable]: "https://127.0.0.1:1" })

    expect((await ask(port, read)).status).toBe(502)
  })

  test("doesn't replace the checker's, which is still required", async () => {
    const { child, output, closed } = run({
      CHECKER_URL: undefined,
      [variable]: "http://127.0.0.1:1",
    })
    await closed

    expect(child.exitCode).toBe(1)
    expect(output.stderr).toBe("dashboard can't start: CHECKER_URL is not set\n")
  })
})
