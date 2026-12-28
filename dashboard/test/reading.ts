import { screen, within } from "@testing-library/react"
import { expect } from "vitest"

export type Row = {
  name: string
  health: string
  result: string
  status?: number
  duration_ms?: number
  failed_in_a_row: number
  probed_at?: string
}

const clockTime = /\b\d\d:\d\d:\d\d$/
const age = /^\d+[smhd] ago$/

export const orders: Row = {
  name: "orders",
  health: "unhealthy",
  result: "FAIL",
  status: 500,
  duration_ms: 12,
  failed_in_a_row: 3,
  probed_at: "2026-12-28T14:02:07Z",
}

export const billing: Row = {
  name: "billing",
  health: "healthy",
  result: "OK",
  status: 200,
  duration_ms: 3,
  failed_in_a_row: 0,
  probed_at: "2026-12-28T14:02:05Z",
}

export const search: Row = {
  name: "search",
  health: "unknown",
  result: "PENDING",
  failed_in_a_row: 0,
}

export function answerWith(changes: object = {}) {
  return {
    now: "2026-12-28T14:02:09Z",
    stale: false,
    failure_threshold: 2,
    targets: [orders, billing, search],
    ...changes,
  }
}

export function reply(changes: object = {}) {
  return Response.json(answerWith(changes))
}

export function setTimeZone(zone: string) {
  process.env.TZ = zone
}

export function readable(element: Element) {
  const copy = element.cloneNode(true) as Element
  copy.querySelectorAll("[aria-hidden='true']").forEach((part) => part.remove())
  return copy
}

export function rowButtons() {
  return screen
    .queryAllByRole("listitem")
    .map((row) => within(row).getByRole<HTMLButtonElement>("button"))
}

export function readPanel() {
  const panel = screen.queryByRole("region", { name: "Selected target" })
  if (!panel) {
    return undefined
  }
  const details = within(panel)
    .getAllByRole("term")
    .map((label) => [
      label.textContent ?? "",
      Array.from(
        readable(label.nextElementSibling!).childNodes,
        (part) => part.textContent
      ),
    ])
  return {
    name: panel.firstElementChild!.textContent ?? "",
    details: Object.fromEntries(details) as Record<string, string[]>,
  }
}

function readSelection(rows: PageRow[]) {
  const panel = readPanel()
  const buttons = rowButtons()
  const selected = buttons.findIndex((button) =>
    button.hasAttribute("aria-current")
  )
  if (rows.length === 0) {
    expect(panel).toBeUndefined()
    return undefined
  }
  expect(buttons.map((button) => button.getAttribute("aria-current"))).toEqual(
    buttons.map((_, index) => (index === selected ? "true" : null))
  )
  const list = screen.getByRole("region", { name: "Targets" })
  const tabStops = [list, ...list.querySelectorAll<HTMLElement>("*")].filter(
    ({ tabIndex }) => tabIndex >= 0
  )
  expect(tabStops).toEqual([buttons[selected]])
  const { name, health, result, duration, time } = rows[selected]
  const status = /\d+$/.exec(result)?.[0]
  expect(panel).toEqual({
    name,
    details: {
      Status: [health, result.replace(/ \d+$/, "")],
      "Failed in a row": [expect.stringMatching(/^\d+( of \d+)?$/)],
      Received: [status ?? "none"],
      Duration: [duration],
      [health.startsWith("was ") ? "Probed at" : "Age"]: [time],
    },
  })
  return name
}

type PageRow = {
  health: string
  name: string
  result: string
  duration: string
  time: string
}

export function readPage() {
  const [, summary, latest] = Array.from(
    document.querySelector("header")!.children,
    (part) => part.textContent ?? ""
  )
  const alerts = screen.queryAllByRole("alert")
  expect(alerts.length).toBeLessThanOrEqual(1)
  const rows = screen.queryAllByRole("listitem").map((row) => {
    const [health, name, result, duration, time] = Array.from(row.children)
      .filter((part) => part.getAttribute("aria-hidden") !== "true")
      .map((part) => part.textContent ?? "")
    return { health, name, result, duration, time }
  })
  const groups = screen
    .queryAllByRole("heading", { level: 2 })
    .map((heading) => heading.textContent ?? "")
  return {
    summary,
    latest,
    alert: alerts[0]?.textContent ?? "",
    groups,
    rows,
    selected: readSelection(rows),
  }
}

function expectHeaderAndRowsToAgree({ summary, rows }: Page) {
  const bad = rows.filter(({ health }) => health.endsWith("unhealthy"))
  if (bad.length > 0) {
    expect(summary).toContain(`${bad.length} of ${rows.length} `)
    expect(summary).toContain("unhealthy")
  } else {
    expect(summary).not.toContain("unhealthy")
    expect(summary).toContain(`${rows.length} `)
  }
}

type Page = ReturnType<typeof readPage>

export function expectCurrent() {
  const page = readPage()
  const times = page.rows.map(({ time }) => time).filter((time) => time !== "-")
  expect(page.rows.length).toBeGreaterThan(0)
  expect(times.length).toBeGreaterThan(0)
  expect(times.filter((time) => !age.test(time))).toEqual([])
  expect(page.rows.map(({ health }) => health).join()).not.toMatch(/\bwas\b/)
  expect(page.summary).not.toMatch(/\b(was|were)\b/)
  expect(times.some((time) => page.latest.endsWith(` ${time}`))).toBe(true)
  expect(page.alert).toBe("")
  expect(page.groups.join()).not.toMatch(/\b(needed|were)\b/i)
  expect(document.body.textContent).not.toMatch(/\d\d:\d\d/)
  expectHeaderAndRowsToAgree(page)
  return page
}

export function expectOld() {
  const page = readPage()
  const times = page.rows.map(({ time }) => time).filter((time) => time !== "-")
  expect(page.rows.length).toBeGreaterThan(0)
  expect(times.filter((time) => !clockTime.test(time))).toEqual([])
  expect(
    page.rows.filter(({ health }) => !/^was (un)?(healthy|known)$/.test(health))
  ).toEqual([])
  expect(page.summary).toMatch(/\b(was|were)\b/)
  expect(page.groups).not.toContain("Needs attention")
  expect(page.groups).not.toContain("Healthy")
  expect(document.body.textContent).not.toMatch(/\bago\b/)
  if (times.length > 0) {
    const newest = times.toSorted().at(-1)!
    expect(page.latest).toMatch(new RegExp(`${newest}$`))
  }
  expectHeaderAndRowsToAgree(page)
  return page
}
