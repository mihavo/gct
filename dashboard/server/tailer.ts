import { Hono } from "hono"
import { openStream } from "./answer.ts"

export function tailerReads(tailerUrl: URL) {
  return new Hono().get("/api/lines", async (c) => {
    c.header("Cache-Control", "no-store")
    const address = new URL("/lines", tailerUrl)
    const after = c.req.query("after")
    if (after !== undefined) {
      address.searchParams.set("after", after)
    }
    try {
      const lines = await openStream(address, c.req.raw.signal)
      return c.body(lines, 200, { "Content-Type": "text/event-stream" })
    } catch {
      return c.json({ error: "can't reach the tailer" }, 502)
    }
  })
}
