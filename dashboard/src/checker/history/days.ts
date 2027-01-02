import {
  dayLength,
  type History,
  type Outage,
  type TargetHistory,
} from "@/history"

const minute = 60_000

export type DayState =
  | "healthy"
  | "under 30m"
  | "under 2h"
  | "2h or more"
  | "not running"
  | "no data"

export type Day = {
  start: number
  end: number
  isKept: boolean
  healthy: number
  unhealthy: number
  state: DayState
}

export const ranges = [30, 90] as const

export type Range = (typeof ranges)[number]

export function daysOf(
  history: History,
  target: TargetHistory,
  range: Range,
  daysRun: Set<number>
) {
  const today = startOfDay(Date.parse(history.now))
  const keptFrom = Date.parse(history.kept_from)
  const totals = new Map(
    target.days.map((total) => [Date.parse(total.day), total])
  )
  return Array.from({ length: range }, (_, index): Day => {
    const start = today - (range - 1 - index) * dayLength
    const end = start + dayLength
    const isKept = start >= keptFrom
    const total = isKept ? totals.get(start) : undefined
    const healthy = total?.healthy_ms ?? 0
    const unhealthy = total?.unhealthy_ms ?? 0
    const state =
      healthy + unhealthy > 0
        ? stateOf(unhealthy)
        : !isKept || start === today || daysRun.has(start)
          ? "no data"
          : "not running"
    return { start, end, isKept, healthy, unhealthy, state }
  })
}

export function daysRunIn({ running, now }: History) {
  const first = startOfDay(Date.parse(now)) - Math.max(...ranges) * dayLength
  const days = new Set<number>()
  for (const { from, to } of running) {
    const end = Date.parse(to)
    const start = Math.max(first, startOfDay(Date.parse(from)))
    for (let day = start; day < end; day += dayLength) {
      days.add(day)
    }
  }
  return days
}

export function uptimeOf(days: Day[]) {
  const healthy = sum(days.map((day) => day.healthy))
  const known = healthy + sum(days.map((day) => day.unhealthy))
  return known === 0 ? undefined : Math.floor((healthy * 10_000) / known)
}

export function outagesOn(day: Day, { outages }: TargetHistory, now: number) {
  if (!day.isKept) {
    return []
  }
  return outages
    .filter(
      ({ from, to }) =>
        Date.parse(from) < day.end && endOf(to, now) > day.start
    )
    .toReversed()
}

export function lengthOf({ from, to }: Outage, now: number) {
  return Math.max(0, endOf(to, now) - Date.parse(from))
}

function startOfDay(time: number) {
  return Math.floor(time / dayLength) * dayLength
}

function endOf(to: string | undefined, now: number) {
  return to === undefined ? now : Date.parse(to)
}

function stateOf(unhealthy: number): DayState {
  if (unhealthy === 0) {
    return "healthy"
  }
  if (unhealthy < 30 * minute) {
    return "under 30m"
  }
  return unhealthy < 120 * minute ? "under 2h" : "2h or more"
}

function sum(numbers: number[]) {
  return numbers.reduce((total, number) => total + number, 0)
}
