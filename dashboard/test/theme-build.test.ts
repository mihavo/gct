import { execFile } from "node:child_process"
import path from "node:path"
import { promisify } from "node:util"
import { afterEach, beforeAll, beforeEach, describe, expect, test } from "vitest"
import { ask, copyDashboard } from "./running-server"
import {
  attributeOf,
  brokenStorageNames,
  brokenStorages,
  choices,
  forgetTheme,
  inlineScripts,
  parsePage,
  runInlineScripts,
  shownTheme,
  sourcePage,
  storageKey,
  type Choice,
} from "./theme"

const { copy, start } = copyDashboard()

beforeAll(async () => {
  await promisify(execFile)(
    path.join(import.meta.dirname, "../node_modules/.bin/vite"),
    ["build", "--outDir", copy.dist, "--emptyOutDir"],
    {
      cwd: path.join(import.meta.dirname, ".."),
      env: { ...process.env, NODE_ENV: "production" },
    }
  )
}, 60_000)

beforeEach(forgetTheme)

afterEach(() => {
  document.querySelectorAll("style").forEach((style) => style.remove())
  document.body.replaceChildren()
  forgetTheme()
})

const addresses = ["/", "/index.html", "/checker", "/gate", "/tailer"]

describe("the page the server sends", () => {
  test("sets the theme in its head, before its styles and its bundle", async () => {
    const { port } = await start()
    const [source] = inlineScripts(sourcePage)

    for (const address of addresses) {
      const { body, headers } = await ask(port, address)
      const scripts = inlineScripts(body)
      expect(scripts, address).toHaveLength(1)
      const [script] = scripts
      expect(script.textContent).toBe(source.textContent)
      expect(script.getAttributeNames()).toEqual([])
      expect(script.closest("head")).not.toBeNull()
      const loaded = script.ownerDocument.querySelectorAll(
        "script[src], link[rel=stylesheet]"
      )
      expect(loaded.length).toBeGreaterThanOrEqual(2)
      for (const element of loaded) {
        expect(
          script.compareDocumentPosition(element) &
            Node.DOCUMENT_POSITION_FOLLOWING
        ).toBeTruthy()
      }
      expect(headers["content-security-policy"]).toBeUndefined()
    }
  })

  test("runs its script for every stored value", async () => {
    const { port } = await start()
    const { body } = await ask(port, "/gate")

    for (const [stored, shown] of [
      ["light", "light"],
      ["dark", "dark"],
      ["system", null],
      ["Dark", null],
      ["", null],
      ["<script>", null],
    ] as const) {
      forgetTheme()
      localStorage.setItem(storageKey, stored)
      runInlineScripts(body)
      expect(shownTheme(), stored).toBe(shown)
    }
    for (const name of brokenStorageNames) {
      forgetTheme()
      brokenStorages[name]()
      runInlineScripts(body)
      expect(shownTheme(), name).toBeNull()
    }
  })
})

type System = "light" | "dark"

async function loadStyles() {
  const { port } = await start()
  const page = parsePage((await ask(port, "/")).body)
  const address = page
    .querySelector("link[rel=stylesheet]")!
    .getAttribute("href")!
  return (await ask(port, address)).body
}

function applyStyles(css: string, system: System) {
  document.querySelectorAll("style").forEach((style) => style.remove())
  const style = document.createElement("style")
  style.textContent = css
  document.head.append(style)
  return settle(style.sheet!, system)
}

function settle(parent: CSSStyleSheet | CSSGroupingRule, system: System) {
  let settled = 0
  for (let index = parent.cssRules.length - 1; index >= 0; index--) {
    const rule = parent.cssRules[index]
    if (rule instanceof CSSMediaRule) {
      const scheme = /^\(prefers-color-scheme:\s*(light|dark)\)$/.exec(
        rule.conditionText
      )
      if (!scheme && rule.conditionText.includes("color-scheme")) {
        throw new Error(`this test can't read ${rule.conditionText}`)
      }
      if (scheme) {
        settled++
        const inside = Array.from(rule.cssRules, ({ cssText }) => cssText)
        parent.deleteRule(index)
        if (scheme[1] === system) {
          inside.forEach((text, offset) =>
            parent.insertRule(text, index + offset)
          )
        }
        continue
      }
    }
    if (rule instanceof CSSGroupingRule && !(rule instanceof CSSStyleRule)) {
      settled += settle(rule, system)
    }
  }
  return settled
}

function customProperties(css: string) {
  const own = css.matchAll(/(--(?!tw-|lightningcss-)[\w-]+):/g)
  return [...new Set(Array.from(own, ([, name]) => name))]
}

function setChoice(choice: Choice) {
  forgetTheme()
  localStorage.setItem(storageKey, choice)
  runInlineScripts()
  expect(shownTheme()).toBe(attributeOf(choice))
}

function look(css: string, choice: Choice, system: System) {
  expect(applyStyles(css, system)).toBeGreaterThan(0)
  setChoice(choice)
  const raised = document.createElement("div")
  raised.className = "shadow-xs dark:shadow-none"
  document.body.replaceChildren(raised)
  const rootStyle = getComputedStyle(document.documentElement)
  return {
    colorScheme: rootStyle.getPropertyValue("color-scheme"),
    shadow: getComputedStyle(raised).getPropertyValue("--tw-shadow"),
    values: Object.fromEntries(
      customProperties(css).map((name) => [
        name,
        rootStyle.getPropertyValue(name),
      ])
    ),
  }
}

const themed = [
  "--background",
  "--foreground",
  "--card",
  "--secondary",
  "--muted-foreground",
  "--accent",
  "--destructive",
  "--destructive-soft",
  "--destructive-text",
  "--border",
  "--control",
  "--ring",
  "--quiet",
  "--healthy",
  "--healthy-soft",
  "--healthy-text",
  "--unknown",
  "--unknown-soft",
  "--hover",
  "--square",
  "--square-soft",
  "--active",
]

describe("the built styles", () => {
  test("follow the system with System and only the choice otherwise", async () => {
    const css = await loadStyles()
    const light = look(css, "system", "light")
    const dark = look(css, "system", "dark")

    expect(
      Object.keys(light.values)
        .filter((name) => light.values[name] !== dark.values[name])
        .sort()
    ).toEqual(expect.arrayContaining([...themed].sort()))
    expect(light.values["--background"]).toBe("#f3f3f5")
    expect(dark.values["--background"]).toBe("#0b0b0d")
    expect(light.shadow).not.toBe(dark.shadow)
    expect(dark.shadow).toBe("0 0 #0000")

    for (const system of ["light", "dark"] as const) {
      const chosenLight = look(css, "light", system)
      const chosenDark = look(css, "dark", system)
      expect(chosenLight.values, system).toEqual(light.values)
      expect(chosenLight.shadow, system).toBe(light.shadow)
      expect(chosenDark.values, system).toEqual(dark.values)
      expect(chosenDark.shadow, system).toBe(dark.shadow)
    }
  })

  test("give scroll bars and form controls the same theme", async () => {
    const css = await loadStyles()
    const expected = { system: "light dark", light: "light", dark: "dark" }

    for (const choice of choices) {
      for (const system of ["light", "dark"] as const) {
        expect(look(css, choice, system).colorScheme, `${choice}, ${system}`).toBe(
          expected[choice]
        )
      }
    }
  })
})
