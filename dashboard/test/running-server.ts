import { type ChildProcess, spawn } from "node:child_process"
import { type EventEmitter, once } from "node:events"
import { cp, mkdir, mkdtemp, realpath, rm, symlink } from "node:fs/promises"
import {
  type Agent,
  createServer,
  type IncomingMessage,
  request,
  type RequestListener,
  type ServerResponse,
} from "node:http"
import { type AddressInfo, connect } from "node:net"
import { tmpdir } from "node:os"
import path from "node:path"
import { afterAll, beforeAll, onTestFinished } from "vitest"

const dashboardDir = path.join(import.meta.dirname, "..")

export const nowhere = "http://127.0.0.1:1"

export function copyDashboard() {
  const copy = { dir: "", dist: "" }

  beforeAll(async () => {
    copy.dir = await realpath(await mkdtemp(path.join(tmpdir(), "dashboard-")))
    copy.dist = path.join(copy.dir, "dist")
    await cp(path.join(dashboardDir, "server"), path.join(copy.dir, "server"), {
      recursive: true,
    })
    await symlink(
      path.join(dashboardDir, "node_modules"),
      path.join(copy.dir, "node_modules")
    )
    await cp(
      path.join(dashboardDir, "package.json"),
      path.join(copy.dir, "package.json")
    )
    await mkdir(copy.dist)
    await cp(
      path.join(dashboardDir, "index.html"),
      path.join(copy.dist, "index.html")
    )
  })

  afterAll(() => rm(copy.dir, { recursive: true, force: true }))

  function run(env: Record<string, string | undefined>) {
    const child = spawn(process.execPath, ["server/main.ts"], {
      cwd: copy.dir,
      env: {
        ...process.env,
        HOST: undefined,
        PORT: "0",
        CHECKER_URL: nowhere,
        GATE_URL: undefined,
        TAILER_URL: undefined,
        ...env,
      },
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

  async function start(env: Record<string, string | undefined> = {}) {
    const started = run(env)
    const { child, output } = started
    const port = await new Promise<number>((resolve, reject) => {
      child.stdout.on("data", () => {
        const match = /:(\d+)\n/.exec(output.stdout)
        if (match) {
          resolve(Number(match[1]))
        }
      })
      child.once("close", () => reject(new Error(output.stderr)))
    })
    return { ...started, port }
  }

  return { copy, run, start }
}

function whenClosed(emitter: EventEmitter) {
  return new Promise<void>((resolve) => {
    emitter.once("close", () => resolve())
  })
}

export async function askRaw(port: number, target: string) {
  const { socket, closed } = await openConnection(
    port,
    `GET ${target} HTTP/1.1\r\nHost: dashboard\r\nConnection: close\r\n\r\n`
  )
  const chunks: Buffer[] = []
  socket.on("data", (chunk: Buffer) => chunks.push(chunk))
  await closed
  const answer = Buffer.concat(chunks).toString()
  return { status: Number(/^HTTP\/1\.1 (\d{3}) /.exec(answer)?.[1]), answer }
}

export type Asked = {
  request: IncomingMessage
  response: ServerResponse
  closed: Promise<unknown>
  isClosed: () => boolean
}

export async function startProgram(answer: RequestListener = () => {}) {
  const asked: Asked[] = []
  const server = createServer((request, response) => {
    let isClosed = false
    const closed = whenClosed(response).then(() => {
      isClosed = true
    })
    asked.push({ request, response, closed, isClosed: () => isClosed })
    answer(request, response)
    server.emit("asked")
  })
  server.listen(0, "127.0.0.1")
  await once(server, "listening")
  onTestFinished(() => {
    server.close()
    server.closeAllConnections()
  })
  const { port } = server.address() as AddressInfo
  return {
    port,
    url: `http://127.0.0.1:${port}`,
    asked,
    urls: () => asked.map(({ request }) => request.url),
    turn: async (count: number) => {
      while (asked.length < count) {
        await once(server, "asked")
      }
      return asked[count - 1]
    },
  }
}

type Options = {
  method?: string
  headers?: Record<string, string>
  body?: string
  agent?: Agent
}

function send(port: number, target: string, options: Options) {
  const { method = "GET", headers = {}, body, agent = false } = options
  const sent = request({
    host: "127.0.0.1",
    port,
    path: target,
    method,
    headers: {
      ...headers,
      ...(body && { "Content-Length": String(Buffer.byteLength(body)) }),
    },
    agent,
  })
  sent.end(body)
  return sent
}

export async function ask(port: number, target: string, options: Options = {}) {
  const [response] = (await once(send(port, target, options), "response")) as [
    IncomingMessage,
  ]
  const chunks: Buffer[] = []
  for await (const chunk of response) {
    chunks.push(chunk)
  }
  const bytes = Buffer.concat(chunks)
  const body = bytes.toString()
  return {
    status: response.statusCode,
    headers: response.headers,
    bytes,
    body,
    raw: response.rawHeaders.join("\n") + body,
  }
}

export async function openLines(port: number, options: Options = {}) {
  const sent = send(port, "/api/lines", options)
  sent.on("error", () => {})
  const [response] = (await once(sent, "response")) as [IncomingMessage]
  const pieces: Buffer[] = []
  response.on("data", (piece: Buffer) => pieces.push(piece))
  response.on("error", () => {})
  const closed = whenClosed(response)
  onTestFinished(() => {
    sent.destroy()
  })
  const received = () => Buffer.concat(pieces)
  return {
    response,
    received,
    closed,
    leave: () => sent.destroy(),
    gets: async (bytes: number) => {
      while (pieces.reduce((sum, { length }) => sum + length, 0) < bytes) {
        await once(response, "data")
      }
      return received()
    },
  }
}

export async function openConnection(port: number, sent: string) {
  const socket = connect({ host: "127.0.0.1", port })
  socket.on("error", () => {})
  const closed = whenClosed(socket)
  onTestFinished(() => {
    socket.destroy()
  })
  await once(socket, "connect")
  socket.write(sent)
  return { socket, closed }
}

export function hasExited(child: ChildProcess) {
  return child.exitCode !== null || child.signalCode !== null
}
