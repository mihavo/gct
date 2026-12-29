import { Hono } from "hono"
import { readAnswer } from "./answer.ts"

export function gateReads(gateUrl: URL) {
  return new Hono().get("/api/routes", async (c) => {
    c.header("Cache-Control", "no-store")
    try {
      const answer = await readAnswer(new URL("/routes", gateUrl))
      return c.body(answer, 200, { "Content-Type": "application/json" })
    } catch {
      return c.json({ error: "can't reach the gate" }, 502)
    }
  })
}
