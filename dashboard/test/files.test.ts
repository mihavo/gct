import { execFile } from "node:child_process"
import { mkdir, readdir, readFile, writeFile } from "node:fs/promises"
import path from "node:path"
import { promisify } from "node:util"
import { beforeAll, describe, expect, test } from "vitest"
import { ask, askRaw, copyDashboard } from "./running-server"

const { copy, start } = copyDashboard()
const secret = "not for the browser"
const built: string[] = []

beforeAll(async () => {
  await promisify(execFile)(
    path.join(import.meta.dirname, "../node_modules/.bin/vite"),
    ["build", "--outDir", copy.dist, "--emptyOutDir"],
    {
      cwd: path.join(import.meta.dirname, ".."),
      env: { ...process.env, NODE_ENV: "production" },
    }
  )
  const entries = await readdir(copy.dist, {
    recursive: true,
    withFileTypes: true,
  })
  built.push(
    ...entries
      .filter((entry) => entry.isFile())
      .map(({ parentPath, name }) =>
        path.relative(copy.dist, path.join(parentPath, name))
      )
  )
  await mkdir(path.join(copy.dir, "dist-old"))
  await mkdir(path.join(copy.dir, "assets"))
  for (const file of ["secret.txt", "dist-old/secret.txt", "assets/secret.txt"]) {
    await writeFile(path.join(copy.dir, file), secret)
  }
}, 60_000)

const types: Record<string, RegExp> = {
  ".html": /^text\/html\b/,
  ".js": /^text\/javascript\b/,
  ".css": /^text\/css\b/,
  ".woff2": /^font\/woff2$/,
}

describe("the files of a real build", () => {
  test("are all served with their own content type", async () => {
    const { port } = await start()
    expect(new Set(built.map((file) => path.extname(file)))).toEqual(
      new Set(Object.keys(types))
    )

    for (const file of built) {
      const { status, headers, bytes } = await ask(port, `/${file}`)
      expect.soft(status, file).toBe(200)
      expect
        .soft(headers["content-type"], file)
        .toMatch(types[path.extname(file)])
      if (file !== "index.html") {
        const onDisk = await readFile(path.join(copy.dist, file))
        expect.soft(bytes.equals(onDisk), file).toBe(true)
      }
    }
  })

  test("are the ones the page and its styles ask for", async () => {
    const { port } = await start()
    const html = (await ask(port, "/gate")).body
    const page = new DOMParser().parseFromString(html, "text/html")
    const linked = [
      ...Array.from(page.querySelectorAll("script"), (script) =>
        script.getAttribute("src")
      ),
      ...Array.from(page.querySelectorAll("link"), (link) =>
        link.getAttribute("href")
      ),
    ]
    const styles = linked.find((address) => address?.endsWith(".css"))
    const { body } = await ask(port, styles!)
    const fonts = Array.from(
      body.matchAll(/url\(["']?(\/[^"')]+)/g),
      ([, address]) => address
    )
    expect(linked.length).toBeGreaterThanOrEqual(2)
    expect(fonts.length).toBeGreaterThan(0)

    for (const address of [...linked, ...fonts]) {
      expect.soft((await ask(port, address!)).status, address!).toBe(200)
    }
  })

  test("are a 404 when they are missing or somewhere else", async () => {
    const { port } = await start()
    const script = built.find((file) => file.endsWith(".js"))!

    for (const target of [
      "/assets",
      "/assets/",
      "/assets/missing.js",
      "/assets/missing/index.html",
      `/${path.basename(script)}`,
      `/${script}/`,
      `/${script}.map`,
      `/gate/${script}`,
      `/scripts/${path.basename(script)}`,
      "/favicon.ico",
      "/unknown",
    ]) {
      const { status, headers } = await ask(port, target)
      expect.soft(status, target).toBe(404)
      expect.soft(headers["content-type"], target).toMatch(/^text\/plain\b/)
    }
  })
})

const waysIn = [
  "/",
  "//",
  "/./",
  "/%2e/",
  "/x/../",
  "/%2f",
  "/assets/",
  "/assets/../",
  "/assets/x/../../",
  "/assets/./../",
  "/assets//../",
  "/assets/%2e%2e/",
  "/assets/..%2f",
  "/assets/%2e%2e%2f",
  "/assets/%252e%252e/",
  "/assets/%252e%252e%252f",
  "/assets/..\\",
  "/assets/..%5c",
  "/assets/....//",
  "/assets%2f..%2f",
  "/%61ssets/..%2f",
  "/ASSETS/../",
  "http://dashboard/assets/..%2f",
]

test("no spelling of an address sends the page as it was built", async () => {
  const { port } = await start()
  const inBuild = await readFile(path.join(copy.dist, "index.html"), "utf8")
  expect(inBuild).toContain('name="set-up-pages" content="gate tailer"')
  const spellings = [
    "index.html",
    "%69ndex.html",
    "%2569ndex.html",
    "index%2ehtml",
    "index%252ehtml",
    "INDEX.HTML",
    "Index.html",
    "index.html/",
    "index.html%2f",
    "index.html%00",
    "index.html;x",
    "index.html?x",
    "",
  ]

  for (const wayIn of waysIn) {
    for (const spelling of spellings) {
      const target = wayIn + spelling
      const { status, answer } = await askRaw(port, target)
      expect.soft([200, 400, 404], target).toContain(status)
      expect.soft(answer, target).not.toMatch(/content="[^"]*(gate|tailer)/)
      if (status === 200) {
        expect
          .soft(answer, target)
          .toContain('name="set-up-pages" content="checker"')
      }
    }
  }
})

test("no way out of the assets reads another file", { timeout: 20_000 }, async () => {
  const { port } = await start()

  for (const wayIn of [
    ...waysIn,
    "/assets/../../",
    "/assets/..%2f..%2f",
    "/assets/%2e%2e%2f%2e%2e%2f",
    "/assets/..\\..\\",
    "/assets/..%5c..%5c",
    `/assets/${copy.dir}/`,
    `/assets/..%2f..${encodeURIComponent(copy.dir)}%2f`,
  ]) {
    for (const file of [
      "secret.txt",
      "dist-old/secret.txt",
      "package.json",
      "server/main.ts",
    ]) {
      const { status, answer } = await askRaw(port, wayIn + file)
      expect.soft(answer, wayIn + file).not.toContain(secret)
      expect.soft([400, 404], wayIn + file).toContain(status)
    }
  }
})
