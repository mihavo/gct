import { serveStatic } from "@hono/node-server/serve-static"
import { Hono } from "hono"

const checkerTimeoutMs = 5000

export function createApp(checkerUrl: URL, pageDir: string) {
  const app = new Hono()

  app.get("/api/targets", async (c) => {
    c.header("Cache-Control", "no-store")
    try {
      const answer = await readTargets(checkerUrl)
      return c.body(answer, 200, { "Content-Type": "application/json" })
    } catch {
      return c.json({ error: "can't reach the checker" }, 502)
    }
  })

  app.get("*", serveStatic({ root: pageDir }))

  return app
}

async function readTargets(checkerUrl: URL) {
  const controller = new AbortController()
  const timer = setTimeout(() => controller.abort(), checkerTimeoutMs)
  try {
    const response = await fetch(new URL("/targets", checkerUrl), {
      redirect: "manual",
      signal: controller.signal,
    })
    if (response.status !== 200) {
      await response.body?.cancel()
      throw new Error(`the checker answered ${response.status}`)
    }
    return await response.text()
  } finally {
    clearTimeout(timer)
  }
}
