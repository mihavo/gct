import { fileURLToPath } from "node:url"
import { serve } from "@hono/node-server"
import { createApp } from "./app.ts"
import { parseCheckerUrl } from "./config.ts"

const shutdownTimeoutMs = 8000

function readCheckerUrl() {
  try {
    return parseCheckerUrl(process.env.CHECKER_URL)
  } catch (error) {
    console.error(`dashboard can't start: ${(error as Error).message}`)
    process.exit(1)
  }
}

const app = createApp(
  readCheckerUrl(),
  fileURLToPath(new URL("../dist", import.meta.url))
)

const server = serve(
  {
    fetch: app.fetch,
    hostname: "127.0.0.1",
    port: Number(process.env.PORT || 3000),
  },
  ({ address, port }) =>
    console.log(`dashboard listening on http://${address}:${port}`)
)

function stop() {
  server.close()
  setTimeout(() => {
    if ("closeAllConnections" in server) {
      server.closeAllConnections()
    }
  }, shutdownTimeoutMs).unref()
}

process.once("SIGINT", stop)
process.once("SIGTERM", stop)
