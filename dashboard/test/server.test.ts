import { type ChildProcess, spawn } from "node:child_process"
import { once } from "node:events"
import { cp, mkdir, mkdtemp, realpath, rm, symlink, writeFile } from "node:fs/promises"
import {
  Agent,
  createServer,
  type IncomingHttpHeaders,
  type IncomingMessage,
  request,
  type RequestListener,
} from "node:http"
import { type AddressInfo, connect } from "node:net"
import { networkInterfaces, tmpdir } from "node:os"
import path from "node:path"
import { afterAll, beforeAll, describe, expect, onTestFinished, test } from "vitest"

const dashboardDir = path.join(import.meta.dirname, "..")
const targets = '{"targets":[{"name":"orders","health":"healthy"}]}'
const unreachable = '{"error":"can\'t reach the checker"}'
const page = "<!doctype html><title>the page</title>"
const script = "console.log('the script')"
const secret = "not for the browser"
const beforeTheLimit = 5000
const dockerKillsAfter = 10_000

let copy: string

beforeAll(async () => {
  copy = await realpath(await mkdtemp(path.join(tmpdir(), "dashboard-")))
  await cp(path.join(dashboardDir, "server"), path.join(copy, "server"), {
    recursive: true,
  })
  await symlink(
    path.join(dashboardDir, "node_modules"),
    path.join(copy, "node_modules")
  )
  await mkdir(path.join(copy, "dist/assets"), { recursive: true })
  await mkdir(path.join(copy, "dist-old"))
  await writeFile(path.join(copy, "dist/index.html"), page)
  await writeFile(path.join(copy, "dist/assets/page.js"), script)
  await writeFile(path.join(copy, "dist-old/secret.txt"), secret)
  await writeFile(path.join(copy, "secret.txt"), secret)
  await writeFile(
    path.join(copy, "package.json"),
    JSON.stringify({ type: "module", description: secret })
  )
})

afterAll(async () => {
  await rm(copy, { recursive: true, force: true })
})

async function startChecker(answer: RequestListener) {
  const requests: { method?: string; url?: string; headers: IncomingHttpHeaders }[] = []
  const server = createServer((request, response) => {
    const { method, url, headers } = request
    requests.push({ method, url, headers })
    answer(request, response)
  })
  server.listen(0, "127.0.0.1")
  await once(server, "listening")
  onTestFinished(() => {
    server.close()
    server.closeAllConnections()
  })
  const { port } = server.address() as AddressInfo
  return { requests, port, url: `http://127.0.0.1:${port}` }
}

const giveTargets: RequestListener = (_, response) => {
  response.setHeader("Content-Type", "application/json")
  response.end(targets)
}

function run(env: Record<string, string | undefined>) {
  const child = spawn(process.execPath, ["server/main.ts"], {
    cwd: copy,
    env: { ...process.env, HOST: undefined, PORT: "0", ...env },
    stdio: ["ignore", "pipe", "pipe"],
  })
  const output = { stdout: "", stderr: "" }
  child.stdout.on("data", (data) => (output.stdout += data))
  child.stderr.on("data", (data) => (output.stderr += data))
  const closed = once(child, "close")
  onTestFinished(async () => {
    child.kill("SIGKILL")
    await closed
  })
  return { child, output, closed }
}

async function startDashboard(checkerUrl: string, host?: string) {
  const { child, output, closed } = run({ CHECKER_URL: checkerUrl, HOST: host })
  const port = await new Promise<number>((resolve, reject) => {
    child.stdout.on("data", () => {
      const match = /:(\d+)\n/.exec(output.stdout)
      if (match) {
        resolve(Number(match[1]))
      }
    })
    child.once("close", () => reject(new Error(output.stderr)))
  })
  return { child, output, closed, port }
}

type Options = {
  method?: string
  headers?: Record<string, string>
  body?: string
  host?: string
  agent?: Agent
}

async function ask(port: number, target: string, options: Options = {}) {
  const { method = "GET", headers = {}, body, host = "127.0.0.1", agent } = options
  const sent = request({
    host,
    port,
    path: target,
    method,
    headers: {
      ...headers,
      ...(body && { "Content-Length": String(Buffer.byteLength(body)) }),
    },
    agent: agent ?? false,
  })
  sent.end(body)
  const [response] = (await once(sent, "response")) as [IncomingMessage]
  let received = ""
  for await (const chunk of response) {
    received += chunk
  }
  return {
    status: response.statusCode,
    headers: response.headers,
    body: received,
    raw: response.rawHeaders.join("\n") + received,
  }
}

function connects(host: string, port: number) {
  return new Promise<boolean>((resolve) => {
    const socket = connect({ host, port, timeout: 2000 })
    const finish = (connected: boolean) => () => {
      socket.destroy()
      resolve(connected)
    }
    socket.once("connect", finish(true))
    socket.once("timeout", finish(false))
    socket.once("error", finish(false))
  })
}

async function refusesConnections(port: number) {
  while (await connects("127.0.0.1", port)) {}
}

async function open(port: number, sent = "") {
  const socket = connect({ host: "127.0.0.1", port })
  const received = { text: "" }
  socket.on("data", (data) => (received.text += data))
  socket.on("error", () => {})
  const closed = once(socket, "close")
  onTestFinished(() => {
    socket.destroy()
  })
  await once(socket, "connect")
  socket.write(sent)
  return { socket, received, closed }
}

async function startSilentChecker() {
  let heard = () => {}
  const asked = new Promise<void>((resolve) => {
    heard = resolve
  })
  let answerNow = () => {}
  const checker = await startChecker((request, response) => {
    answerNow = () => giveTargets(request, response)
    heard()
  })
  return { ...checker, asked, answer: () => answerNow() }
}

const outsideAddresses = Object.values(networkInterfaces())
  .flatMap((addresses) => addresses ?? [])
  .filter(({ family, internal }) => family === "IPv4" && !internal)
  .map(({ address }) => address)

const hasIPv6 = Object.values(networkInterfaces()).some((addresses) =>
  addresses?.some(({ address }) => address === "::1")
)

function hasExited(child: ChildProcess) {
  return child.exitCode !== null || child.signalCode !== null
}

describe("the page's files", () => {
  test("are sent to the browser", async () => {
    const checker = await startChecker(giveTargets)
    const { port } = await startDashboard(checker.url)

    const root = await ask(port, "/")
    expect(root.status).toBe(200)
    expect(root.headers["content-type"]).toContain("text/html")
    expect(root.body).toBe(page)

    const asset = await ask(port, "/assets/page.js")
    expect(asset.status).toBe(200)
    expect(asset.headers["content-type"]).toContain("text/javascript")
    expect(asset.body).toBe(script)

    expect(checker.requests).toEqual([])
  })

  test("are the only files that can be read", async () => {
    const checker = await startChecker(giveTargets)
    const { port } = await startDashboard(checker.url)
    const outside = [
      "/secret.txt",
      "/package.json",
      "/server/main.ts",
      "/dist/index.html",
      "/../secret.txt",
      "/../dist-old/secret.txt",
      "/assets/../../secret.txt",
      "/..%2fsecret.txt",
      "/..%2Fdist-old%2Fsecret.txt",
      "/assets/..%2f..%2fsecret.txt",
      "/..%5csecret.txt",
      "/%252e%252e/secret.txt",
      "/%252e%252e%252fsecret.txt",
      "//secret.txt",
      `/${path.join(copy, "secret.txt")}`,
      "/index.html%00.txt",
      "/%ff",
      "/assets",
      "/assets/",
    ]

    for (const target of outside) {
      const { status, body } = await ask(port, target)
      expect.soft(body, target).not.toContain(secret)
      expect.soft(status, target).toBe(404)
    }
    expect(checker.requests).toEqual([])
  })

  test("are the only files that a malformed path can read", async () => {
    const checker = await startChecker(giveTargets)
    const { port } = await startDashboard(checker.url)

    for (const target of [
      "/%2e%2e/secret.txt",
      "/%2E%2E/dist-old/secret.txt",
      "/.%2e/secret.txt",
      "/..\\secret.txt",
      "/assets/%2e%2e/%2e%2e/secret.txt",
      "*",
    ]) {
      const { status, body } = await ask(port, target)
      expect.soft(body, target).not.toContain(secret)
      expect.soft(status, target).toBeGreaterThanOrEqual(400)
      expect.soft(status, target).toBeLessThan(500)
    }
    expect(checker.requests).toEqual([])
  })
})

describe("the read of the targets", () => {
  test("passes on nothing from the browser's request", async () => {
    const checker = await startChecker(giveTargets)
    const { port } = await startDashboard(checker.url)

    const { status, body } = await ask(
      port,
      "/api/targets?target=orders&url=http://elsewhere.test/health",
      {
        headers: {
          Authorization: "Bearer browser-token",
          Cookie: "session=browser-cookie",
          "X-Api-Key": "browser-key",
          "X-Forwarded-For": "203.0.113.7",
          "X-HTTP-Method-Override": "DELETE",
          "User-Agent": "browser-agent",
          "Accept-Language": "el",
          "If-None-Match": '"browser-tag"',
          Range: "bytes=0-1",
          Host: "elsewhere.test",
        },
        body: "browser-body",
      }
    )

    expect(status).toBe(200)
    expect(body).toBe(targets)
    expect(checker.requests).toHaveLength(1)
    const [{ method, url, headers }] = checker.requests
    expect(`${method} ${url}`).toBe("GET /targets")
    expect(headers.host).toBe(`127.0.0.1:${checker.port}`)
    for (const name of [
      "authorization",
      "cookie",
      "x-api-key",
      "x-forwarded-for",
      "x-http-method-override",
      "if-none-match",
      "range",
      "content-length",
      "transfer-encoding",
    ]) {
      expect.soft(headers, name).not.toHaveProperty(name)
    }
    expect(JSON.stringify(headers)).not.toMatch(/browser|elsewhere|"el"/)
  })

  test("passes on nothing but the body of the checker's answer", async () => {
    const checker = await startChecker((_, response) => {
      response.setHeader("Set-Cookie", "session=checker")
      response.setHeader("Cache-Control", "public, max-age=3600")
      response.setHeader("ETag", '"checker-tag"')
      response.setHeader("Server", "checker-server")
      response.setHeader("X-Checker-Address", checker.url)
      response.end(targets)
    })
    const { port } = await startDashboard(checker.url)

    const answer = await ask(port, "/api/targets")

    expect(answer.status).toBe(200)
    expect(answer.body).toBe(targets)
    expect(answer.headers["content-type"]).toBe("application/json")
    expect(answer.headers["cache-control"]).toBe("no-store")
    expect(answer.headers).not.toHaveProperty("etag")
    expect(answer.headers).not.toHaveProperty("set-cookie")
    expect(answer.raw).not.toMatch(/checker-|session=/)
    expect(answer.raw).not.toContain(String(checker.port))
  })

  test("asks the checker again every time", async () => {
    let count = 0
    const checker = await startChecker((_, response) => {
      response.setHeader("Cache-Control", "public, max-age=3600")
      response.setHeader("ETag", '"same"')
      response.end(`{"targets":[],"count":${++count}}`)
    })
    const { port } = await startDashboard(checker.url)

    for (const expected of [1, 2, 3]) {
      const { body } = await ask(port, "/api/targets", {
        headers: { "If-None-Match": '"same"' },
      })
      expect(JSON.parse(body).count).toBe(expected)
    }
  })

  test("is all that HEAD asks the checker for", async () => {
    const checker = await startChecker(giveTargets)
    const { port } = await startDashboard(checker.url)

    const { status, body } = await ask(port, "/api/targets", { method: "HEAD" })

    expect(status).toBe(200)
    expect(body).toBe("")
    expect(checker.requests.map(({ method, url }) => `${method} ${url}`)).toEqual([
      "GET /targets",
    ])
  })
})

describe("nothing else reaches the checker", () => {
  test.each([
    "POST",
    "PUT",
    "PATCH",
    "DELETE",
    "OPTIONS",
    "TRACE",
    "PROPFIND",
  ])("with %s", async (method) => {
    const checker = await startChecker(giveTargets)
    const { port } = await startDashboard(checker.url)

    for (const target of ["/api/targets", "/", "/targets"]) {
      const { status } = await ask(port, target, {
        method,
        headers: { "X-HTTP-Method-Override": "GET" },
        ...(method !== "TRACE" && { body: "{}" }),
      })
      expect.soft(status, target).toBe(404)
    }
    expect(checker.requests).toEqual([])
  })

  test("with another path", async () => {
    const checker = await startChecker(giveTargets)
    const { port } = await startDashboard(checker.url)

    for (const target of [
      "/targets",
      "/health",
      "/api",
      "/api/",
      "/api/health",
      "/api/targets/",
      "/api/targets/orders",
      "/api/targets/../health",
      "/api/targets/..%2fhealth",
      "/api/targets%2f..%2fhealth",
      "/api/targets%3fx",
      "/api/targetsx",
      "/API/TARGETS",
      "//api/targets",
      `http://127.0.0.1:${checker.port}/targets`,
      `http://127.0.0.1:${checker.port}/health`,
    ]) {
      const { status } = await ask(port, target)
      expect.soft(status, target).toBe(404)
    }
    expect(checker.requests).toEqual([])
  })
})

describe("the browser gets a 502 without the checker's address", () => {
  const broken: Record<string, RequestListener> = {
    "answers 500": (_, response) => {
      response.writeHead(500, { "X-Address": "127.0.0.1" })
      response.end("127.0.0.1 broke")
    },
    "answers 503 with targets": (_, response) => {
      response.writeHead(503)
      response.end(targets)
    },
    "answers 201 with targets": (_, response) => {
      response.writeHead(201)
      response.end(targets)
    },
    "answers 204": (_, response) => {
      response.writeHead(204)
      response.end()
    },
    "answers 304": (_, response) => {
      response.writeHead(304)
      response.end()
    },
    "redirects to targets": ({ url }, response) => {
      if (url === "/targets") {
        response.writeHead(302, { Location: "/elsewhere" })
        response.end()
      } else {
        response.end(targets)
      }
    },
    "hangs up": (_, response) => {
      response.destroy()
    },
    "hangs up halfway through its answer": (_, response) => {
      response.writeHead(200, { "Content-Length": 1000 })
      response.write(targets, () => response.destroy())
    },
    "doesn't speak HTTP": (_, response) => {
      response.socket?.end("127.0.0.1 says hello\r\n\r\n")
    },
  }

  test.each(Object.entries(broken))("when the checker %s", async (_, answer) => {
    const checker = await startChecker(answer)
    const { port, output } = await startDashboard(checker.url)

    const { status, headers, body, raw } = await ask(port, "/api/targets")

    expect(status).toBe(502)
    expect(body).toBe(unreachable)
    expect(headers["cache-control"]).toBe("no-store")
    expect(headers).not.toHaveProperty("location")
    expect(raw).not.toContain("127.0.0.1")
    expect(raw).not.toContain(String(checker.port))
    expect(checker.requests.map(({ url }) => url)).toEqual(["/targets"])
    expect(output.stderr).toBe("")
  })

  test("when nothing listens there, and works again once it does", async () => {
    let up = false
    const checker = await startChecker((request, response) => {
      if (up) {
        giveTargets(request, response)
      } else {
        response.destroy()
      }
    })
    const gone = await startDashboard("http://127.0.0.1:1")
    const refused = await ask(gone.port, "/api/targets")
    expect(refused.status).toBe(502)
    expect(refused.body).toBe(unreachable)
    expect(refused.raw).not.toContain("127.0.0.1")

    const { port } = await startDashboard(checker.url)
    expect((await ask(port, "/api/targets")).status).toBe(502)
    up = true
    expect((await ask(port, "/api/targets")).body).toBe(targets)
  })
})

describe("CHECKER_URL", () => {
  test.each([
    ["missing", undefined],
    ["empty", ""],
    ["blank", " "],
    ["without http", "localhost:9091"],
    ["only a host", "checker"],
    ["another protocol", "ftp://checker:9091"],
    ["a file", "file:///etc/passwd"],
    ["with a path", "http://checker:9091/targets"],
    ["with a query", "http://checker:9091?a=b"],
    ["with an empty query", "http://checker:9091?"],
    ["with a fragment", "http://checker:9091#a"],
    ["with a password", "http://user:hunter2@checker:9091"],
    ["with an impossible port", "http://checker:99999"],
    ["without a host", "http://"],
  ])("stops the server at startup when it is %s", async (_, checkerUrl) => {
    const { child, output, closed } = run({ CHECKER_URL: checkerUrl })
    await closed

    expect(child.exitCode).toBe(1)
    expect(output.stdout).toBe("")
    expect(output.stderr).toMatch(/^dashboard can't start: CHECKER_URL .+\n$/)
    expect(output.stderr).not.toContain("hunter2")
  })

  test("can end with a slash", async () => {
    const checker = await startChecker(giveTargets)
    const { port } = await startDashboard(`${checker.url}/`)

    expect((await ask(port, "/api/targets")).body).toBe(targets)
    expect(checker.requests.map(({ url }) => url)).toEqual(["/targets"])
  })
})

describe("HOST", () => {
  test.each([
    ["missing", undefined],
    ["empty", ""],
    ["127.0.0.1", "127.0.0.1"],
  ])("keeps the server on 127.0.0.1 when it is %s", async (_, host) => {
    const { port, output } = await startDashboard("http://127.0.0.1:1", host)

    expect(output.stdout).toBe(`dashboard listening on http://127.0.0.1:${port}\n`)
    expect((await ask(port, "/")).body).toBe(page)
    for (const address of ["::1", ...outsideAddresses]) {
      expect.soft(await connects(address, port), "another address").toBe(false)
    }
  })

  test("opens the server to every address when it is 0.0.0.0", async () => {
    const { port, output } = await startDashboard("http://127.0.0.1:1", "0.0.0.0")

    expect(output.stdout).toBe(`dashboard listening on http://0.0.0.0:${port}\n`)
    for (const host of ["127.0.0.1", ...outsideAddresses]) {
      expect.soft((await ask(port, "/", { host })).body).toBe(page)
    }
  })

  test.skipIf(!hasIPv6)("can be an IPv6 address", async () => {
    const { port, output } = await startDashboard("http://127.0.0.1:1", "::1")

    expect(output.stdout).toBe(`dashboard listening on http://[::1]:${port}\n`)
    expect((await ask(port, "/", { host: "::1" })).body).toBe(page)
    expect(await connects("127.0.0.1", port)).toBe(false)
  })

  test.each([
    ["blank", " "],
    ["localhost", "localhost"],
    ["a host name", "dashboard.test"],
    ["every address as a star", "*"],
    ["a URL", "http://127.0.0.1"],
    ["with a port", "127.0.0.1:3000"],
    ["with a space", "127.0.0.1 "],
    ["short", "127.1"],
    ["a number", "0"],
    ["out of range", "127.0.0.256"],
    ["a range", "127.0.0.0/8"],
    ["IPv6 in brackets", "[::1]"],
  ])("stops the server at startup when it is %s", async (_, host) => {
    const { child, output, closed } = run({
      CHECKER_URL: "http://127.0.0.1:1",
      HOST: host,
    })
    await closed

    expect(child.exitCode).toBe(1)
    expect(output.stdout).toBe("")
    expect(output.stderr).toBe(
      "dashboard can't start: HOST must be an IP address, such as 127.0.0.1\n"
    )
  })

  test("stops the server at startup when the machine doesn't have the address", async () => {
    const { child, output, closed } = run({
      CHECKER_URL: "http://127.0.0.1:1",
      HOST: "192.0.2.1",
    })
    await closed

    expect(child.exitCode).toBe(1)
    expect(output.stdout).toBe("")
    expect(output.stderr).toMatch(/^dashboard can't start: .*192\.0\.2\.1.*\n$/)
  })
})

test("a port in use stops the server at startup", async () => {
  const { port } = await startChecker(giveTargets)
  const { child, output, closed } = run({
    CHECKER_URL: "http://127.0.0.1:1",
    PORT: String(port),
  })
  await closed

  expect(child.exitCode).toBe(1)
  expect(output.stdout).toBe("")
  expect(output.stderr).toMatch(
    new RegExp(`^dashboard can't start: .*127\\.0\\.0\\.1:${port}\\n$`)
  )
})

test("other machines can't connect", async () => {
  const { port } = await startDashboard("http://127.0.0.1:1")
  const addresses = Object.values(networkInterfaces())
    .flatMap((addresses) => addresses ?? [])
    .filter(({ family, internal }) => family === "IPv4" && !internal)

  expect(await connects("127.0.0.1", port)).toBe(true)
  for (const { address } of addresses) {
    expect.soft(await connects(address, port), "outside address").toBe(false)
  }
})

describe.each(["SIGTERM", "SIGINT"] as const)("%s", (signal) => {
  test("stops an idle server", async () => {
    const { child, closed, output } = await startDashboard("http://127.0.0.1:1")
    child.kill(signal)
    await closed

    expect(child.exitCode).toBe(0)
    expect(output.stderr).toBe("")
  })

  test("lets a request in flight finish and takes no new connection", async () => {
    let answerNow = () => {}
    const asked = new Promise<void>((resolve) => {
      answerNow = resolve
    })
    let release = () => {}
    const checker = await startChecker((request, response) => {
      release = () => giveTargets(request, response)
      answerNow()
    })
    const { child, closed, port } = await startDashboard(checker.url)
    const inFlight = ask(port, "/api/targets")
    await asked

    child.kill(signal)
    await refusesConnections(port)
    expect(hasExited(child)).toBe(false)
    release()

    const { status, body } = await inFlight
    expect(status).toBe(200)
    expect(body).toBe(targets)
    await closed
    expect(child.exitCode).toBe(0)
  })

  test(
    "closes a kept connection as soon as its request is answered",
    { timeout: beforeTheLimit },
    async () => {
      const checker = await startSilentChecker()
      const { child, closed, port } = await startDashboard(checker.url)
      const agent = new Agent({ keepAlive: true })
      onTestFinished(() => agent.destroy())
      const inFlight = ask(port, "/api/targets", { agent })
      await checker.asked

      child.kill(signal)
      await refusesConnections(port)
      checker.answer()

      const { status, headers, body } = await inFlight
      expect(status).toBe(200)
      expect(headers.connection).toBe("keep-alive")
      expect(body).toBe(targets)
      await closed
      expect(child.exitCode).toBe(0)
    }
  )

  test(
    "doesn't wait for connections without a request",
    { timeout: beforeTheLimit },
    async () => {
      const checker = await startChecker(giveTargets)
      const { child, closed, port } = await startDashboard(checker.url)
      const silent = await open(port)
      const answered = await open(port, "GET / HTTP/1.1\r\nHost: dashboard\r\n\r\n")
      while (!answered.received.text.includes(page)) {
        await once(answered.socket, "data")
      }
      await ask(port, "/")

      child.kill(signal)

      await Promise.all([silent.closed, answered.closed, closed])
      expect(child.exitCode).toBe(0)
    }
  )

  test(
    "answers a request that was only half sent",
    { timeout: beforeTheLimit },
    async () => {
      const checker = await startChecker(giveTargets)
      const { child, closed, port } = await startDashboard(checker.url)
      const half = await open(port, "GET /api/targets HTTP/1.1\r\nHost: dashboard\r\n")
      await ask(port, "/")

      child.kill(signal)
      await refusesConnections(port)
      expect(hasExited(child)).toBe(false)
      half.socket.write("\r\n")

      await half.closed
      expect(half.received.text).toMatch(/^HTTP\/1\.1 200 OK\r\n/)
      expect(half.received.text).toContain(targets)
      await closed
      expect(child.exitCode).toBe(0)
    }
  )

  test(
    "kills the server at once when it comes a second time",
    { timeout: beforeTheLimit },
    async () => {
      const checker = await startSilentChecker()
      const { child, closed, port } = await startDashboard(checker.url)
      const inFlight = expect(ask(port, "/api/targets")).rejects.toThrow()
      await checker.asked
      child.kill(signal)
      await refusesConnections(port)
      expect(hasExited(child)).toBe(false)

      child.kill(signal)

      await closed
      expect(child.signalCode).toBe(signal)
      await inFlight
    }
  )
})

test(
  "a stop waits for a checker that never answers, and for nobody longer than Docker does",
  { timeout: 20_000 },
  async () => {
    const checker = await startSilentChecker()
    const waiting = await startDashboard(checker.url)
    const abandoned = await startDashboard(checker.url)
    const inFlight = ask(waiting.port, "/api/targets")
    await checker.asked
    await open(abandoned.port, "GET / HTTP/1.1\r\nHost: dashboard\r\n")
    await ask(abandoned.port, "/")

    const stopped = performance.now()
    waiting.child.kill("SIGTERM")
    abandoned.child.kill("SIGTERM")

    const { status, body } = await inFlight
    expect(status).toBe(502)
    expect(body).toBe(unreachable)
    await Promise.all([waiting.closed, abandoned.closed])
    expect(performance.now() - stopped).toBeLessThan(dockerKillsAfter)
    expect(waiting.child.exitCode).toBe(0)
    expect(abandoned.child.exitCode).toBe(0)
  }
)
