import { Hono } from "hono"
import { readAnswer } from "./answer.ts"

export function checkerReads(checkerUrl: URL) {
  return new Hono().get("/api/targets", async (c) => {
    c.header("Cache-Control", "no-store")
    try {
      const answer = await readAnswer(new URL("/targets", checkerUrl))
      return c.body(answer, 200, { "Content-Type": "application/json" })
    } catch {
      return c.json({ error: "can't reach the checker" }, 502)
    }
  })
}
