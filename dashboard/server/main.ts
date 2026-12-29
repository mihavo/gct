import type { Server } from "node:http"
import { fileURLToPath } from "node:url"
import { serve } from "@hono/node-server"
import { createApp } from "./app.ts"
import {
  parseCheckerUrl,
  parseGateUrl,
  parseHost,
  parseTailerUrl,
} from "./config.ts"

const shutdownTimeoutMs = 6000

function exitWithError(error: Error): never {
  console.error(`dashboard can't start: ${error.message}`)
  process.exit(1)
}

function readSettings() {
  try {
    return {
      checkerUrl: parseCheckerUrl(process.env.CHECKER_URL),
      gateUrl: parseGateUrl(process.env.GATE_URL),
      tailerUrl: parseTailerUrl(process.env.TAILER_URL),
      host: parseHost(process.env.HOST),
    }
  } catch (error) {
    return exitWithError(error as Error)
  }
}

const { checkerUrl, gateUrl, tailerUrl, host } = readSettings()

const app = createApp(
  checkerUrl,
  fileURLToPath(new URL("../dist", import.meta.url)),
  { gateUrl, tailerUrl }
)

const server = serve(
  {
    fetch: app.fetch,
    hostname: host,
    port: Number(process.env.PORT || 3000),
  },
  ({ address, port, family }) =>
    console.log(
      `dashboard listening on http://${family === "IPv6" ? `[${address}]` : address}:${port}`
    )
) as Server

server.once("error", exitWithError)

function stop() {
  server.close(() => process.exit(0))
  setInterval(() => server.closeIdleConnections(), 100)
  setTimeout(() => server.closeAllConnections(), shutdownTimeoutMs)
}

process.once("SIGINT", stop)
process.once("SIGTERM", stop)
