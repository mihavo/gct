import { readFileSync } from "node:fs"
import path from "node:path"
import { act, fireEvent, screen } from "@testing-library/react"
import { vi } from "vitest"

export const storageKey = "gct-theme"

export const choices = ["system", "light", "dark"] as const

export type Choice = (typeof choices)[number]

const root = document.documentElement
const storage = Object.getOwnPropertyDescriptor(window, "localStorage")!

export const sourcePage = readFileSync(
  path.join(import.meta.dirname, "../index.html"),
  "utf8"
)

export function parsePage(html: string) {
  return new DOMParser().parseFromString(html, "text/html")
}

export function inlineScripts(html: string) {
  return Array.from(parsePage(html).querySelectorAll("script")).filter(
    (script) => !script.hasAttribute("src")
  )
}

export function runInlineScripts(html = sourcePage) {
  for (const { textContent } of inlineScripts(html)) {
    new Function(textContent)()
  }
}

export function forgetTheme() {
  Object.defineProperty(window, "localStorage", storage)
  vi.restoreAllMocks()
  localStorage.clear()
  root.removeAttribute("data-theme")
}

export function shownTheme() {
  return root.getAttribute("data-theme")
}

export function attributeOf(choice: Choice) {
  return choice === "system" ? null : choice
}

export function themeSelect() {
  return screen.getByRole<HTMLSelectElement>("combobox", { name: "Theme" })
}

export function choose(choice: Choice) {
  fireEvent.change(themeSelect(), { target: { value: choice } })
}

function refuse(): never {
  throw new DOMException("not allowed", "SecurityError")
}

export const brokenStorages = {
  "throws on access": () =>
    Object.defineProperty(window, "localStorage", {
      configurable: true,
      get: refuse,
    }),
  "is missing": () =>
    Object.defineProperty(window, "localStorage", {
      configurable: true,
      value: null,
    }),
  "throws on every read and write": () => {
    vi.spyOn(Storage.prototype, "getItem").mockImplementation(refuse)
    vi.spyOn(Storage.prototype, "setItem").mockImplementation(refuse)
  },
  "throws on a write": () => {
    vi.spyOn(Storage.prototype, "setItem").mockImplementation(refuse)
  },
}

export type BrokenStorage = keyof typeof brokenStorages

export const brokenStorageNames = Object.keys(brokenStorages) as BrokenStorage[]

export function tellOtherTab(
  key: string | null = storageKey,
  newValue: string | null = null
) {
  act(() => {
    window.dispatchEvent(new StorageEvent("storage", { key, newValue }))
  })
}

export function showAgain(persisted: boolean) {
  act(() => {
    window.dispatchEvent(new PageTransitionEvent("pageshow", { persisted }))
  })
}
