import { screen, within } from "@testing-library/react"

const day = 24 * 60 * 60_000
const today = Date.parse("2026-12-28")

export const wholeDay = day
export const minute = 60_000

export function dayAgo(days: number) {
  return new Date(today - days * day).toISOString().slice(0, 10)
}

export function goodDays(from = 89) {
  return Array.from({ length: from + 1 }, (_, index) => ({
    day: dayAgo(from - index),
    healthy_ms: from === index ? 14 * 60 * minute : day,
    unhealthy_ms: 0,
  }))
}

export function unhealthyOn(totals: Record<number, number>) {
  return goodDays().map((total, index) => {
    const unhealthy_ms = totals[89 - index] ?? 0
    return {
      ...total,
      healthy_ms: total.healthy_ms - unhealthy_ms,
      unhealthy_ms,
    }
  })
}

export function historyOf(name: string, changes: object = {}) {
  return {
    name,
    complete_from: "2026-09-30T00:00:00Z",
    days: goodDays(),
    outages: [],
    no_data: [],
    ...changes,
  }
}

export function historyWith(changes: object = {}) {
  return {
    now: "2026-12-28T14:02:09Z",
    available: true,
    kept_from: "2026-09-30T00:00:00Z",
    running: [{ from: "2026-09-30T00:00:00Z", to: "2026-12-28T14:02:09Z" }],
    targets: ["orders", "billing", "search"].map((name) => historyOf(name)),
    ...changes,
  }
}

export function strip(name: string) {
  return screen.getByRole("slider", { name: `${name}, history by day` })
}

export function valueText(name: string) {
  return strip(name).getAttribute("aria-valuetext")
}

export function rowNames() {
  return screen
    .queryAllByRole("slider")
    .map((slider) => slider.getAttribute("aria-label")!.replace(/, .*/, ""))
}

export function uptime(name: string) {
  const row = screen
    .getAllByRole("listitem")
    .find((item) => within(item).queryByTitle(name))!
  return row.firstElementChild!.lastElementChild!.textContent!.replace(
    "Uptime ",
    ""
  )
}

export function card() {
  return document.querySelector("[data-day-card]")
}
