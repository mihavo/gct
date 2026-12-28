import { screen } from "@testing-library/react"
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
  return { summary, latest, alert: alerts[0]?.textContent ?? "", groups, rows }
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
