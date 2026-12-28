import { act, fireEvent, screen } from "@testing-library/react"
import { expect } from "vitest"
import { advance, hideTab, openDashboard, showTab } from "./dashboard"
import {
  filterButtons,
  readPage,
  reply,
  rowButtons,
  squareButtons,
  type Row,
} from "./reading"

export type Filter = "All" | "unhealthy" | "unknown" | "healthy"

export const filters: Filter[] = ["All", "unhealthy", "unknown", "healthy"]

export const healths = ["unhealthy", "unknown", "healthy"] as const

export function target(name: string, health = "healthy", result = "OK"): Row {
  if (result === "PENDING") {
    return { name, health, result, failed_in_a_row: 0 }
  }
  return {
    name,
    health,
    result,
    status: { OK: 200, FAIL: 500 }[result],
    duration_ms: 7,
    failed_in_a_row: result === "OK" ? 0 : health === "unhealthy" ? 2 : 1,
    probed_at: "2026-12-28T14:02:07Z",
  }
}

export const kinds = {
  unhealthy: (name: string) => target(name, "unhealthy", "FAIL"),
  unknown: (name: string) => target(name, "unknown", "TIMEOUT"),
  "not probed yet": (name: string) => target(name, "unknown", "PENDING"),
  "healthy after a failure": (name: string) => target(name, "healthy", "FAIL"),
  healthy: (name: string) => target(name),
}

export type Kind = keyof typeof kinds

export const kindNames = Object.keys(kinds) as Kind[]

export const mixed = [
  target("stock"),
  target("carts", "unhealthy", "FAIL"),
  target("search", "unknown", "PENDING"),
  target("auth", "unhealthy", "TIMEOUT"),
  target("email", "healthy", "FAIL"),
  target("fraud", "unknown", "ERROR"),
]

export const shownBy: Record<Filter, string[]> = {
  All: ["auth", "carts", "fraud", "search", "email", "stock"],
  unhealthy: ["auth", "carts"],
  unknown: ["fraud", "search"],
  healthy: ["email", "stock"],
}

export const failure = () => new Response("broke", { status: 500 })

export async function openTargets(targets: Row[]) {
  let answer: () => Response | Promise<Response> = () => reply({ targets })
  let latest = targets
  const page = await openDashboard(() => answer())

  async function next(following: Row[] | (() => Response), changes = {}) {
    if (typeof following === "function") {
      answer = following
    } else {
      latest = following
      answer = () => reply({ targets: following, ...changes })
    }
    await advance(2000)
  }

  return {
    ...page,
    next,
    prepare: (following: Row[]) => {
      latest = following
      answer = () => reply({ targets: following })
    },
    makeOld: async (how: string) => {
      if (how === "hidden") {
        await hideTab()
      } else if (how === "stale") {
        await next(latest, { stale: true })
      } else {
        await next(failure)
      }
    },
    makeCurrent: async () => {
      answer = () => reply({ targets: latest })
      await showTab()
      await advance(2000)
    },
  }
}

export function names() {
  return readPage().rows.map(({ name }) => name)
}

export function row(name: string) {
  return rowButtons().find((button) => button.textContent === name)!
}

export function square(name: string) {
  return squareButtons().find((button) =>
    healths.some(
      (health) =>
        button.title === `${name}, ${health}` ||
        button.title === `${name}, was ${health}`
    )
  )!
}

export function filterButton(filter: Filter) {
  return filterButtons()[filters.indexOf(filter)]
}

export function showAll() {
  return screen.getByRole("button", { name: "Show all targets" })
}

export function clickWithMouse(element: HTMLElement) {
  if (fireEvent.mouseDown(element)) {
    act(() => element.focus())
  }
  fireEvent.mouseUp(element)
  fireEvent.click(element)
}

export function filterBy(filter: Filter) {
  clickWithMouse(filterButton(filter))
  expect(readPage().filter).toBe(filter)
}

export function press(key: string, changes: object = {}) {
  fireEvent.keyDown(document.activeElement!, { key, ...changes })
}

export function focused() {
  const element = document.activeElement
  return rowButtons().some((button) => button === element)
    ? element!.textContent
    : element
}

export function tabStop() {
  const stop = rowButtons().filter(({ tabIndex }) => tabIndex >= 0)
  expect(stop).toHaveLength(1)
  return stop[0].textContent
}
