import { Hono, type Context } from "hono"
import { readAnswer } from "./answer.ts"

export function checkerReads(checkerUrl: URL) {
  const read = (path: string) => async (c: Context) => {
    c.header("Cache-Control", "no-store")
    try {
      const answer = await readAnswer(new URL(path, checkerUrl))
      return c.body(answer, 200, { "Content-Type": "application/json" })
    } catch {
      return c.json({ error: "can't reach the checker" }, 502)
    }
  }
  return new Hono()
    .get("/api/targets", read("/targets"))
    .get("/api/history", read("/history"))
}
