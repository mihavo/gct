import { readFile } from "node:fs/promises"
import path from "node:path"
import { Hono } from "hono"

const addresses = ["/", "/index.html", "/checker", "/gate", "/tailer"]
const setUpPages = /(<meta name="set-up-pages" content=")[^"]*/

export function pages(pageDir: string, setUp: string[]) {
  return new Hono().get("*", async (c, next) => {
    if (!addresses.includes(new URL(c.req.url).pathname)) {
      return next()
    }
    const html = await readFile(path.join(pageDir, "index.html"), "utf8").catch(
      () => undefined
    )
    if (html === undefined) {
      return next()
    }
    c.header("Cache-Control", "no-cache")
    return c.html(html.replace(setUpPages, `$1${setUp.join(" ")}`))
  })
}
