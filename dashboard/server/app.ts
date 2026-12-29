import { serveStatic } from "@hono/node-server/serve-static"
import { Hono } from "hono"
import { checkerReads } from "./checker.ts"
import { gateReads } from "./gate.ts"
import { pages } from "./pages.ts"
import { tailerReads } from "./tailer.ts"

export type OptionalPrograms = { gateUrl?: URL; tailerUrl?: URL }

export function createApp(
  checkerUrl: URL,
  pageDir: string,
  { gateUrl, tailerUrl }: OptionalPrograms = {}
) {
  const app = new Hono()
  const setUp = ["checker"]

  app.route("/", checkerReads(checkerUrl))
  if (gateUrl) {
    app.route("/", gateReads(gateUrl))
    setUp.push("gate")
  }
  if (tailerUrl) {
    app.route("/", tailerReads(tailerUrl))
    setUp.push("tailer")
  }

  app.route("/", pages(pageDir, setUp))
  app.get("/assets/*", serveStatic({ root: pageDir }))

  return app
}
