import {
  lengthOf,
  outagesOn,
  uptimeOf,
  type Day,
  type Range,
} from "@/checker/history/days"
import type { Outage, TargetHistory } from "@/history"
import { formatUtcDate, formatUtcWeekday } from "@/times"

const mostOutages = 4

export type DayWords = {
  date: string
  state: string
  outages: { time: string; result: string; length: string }[]
  notes: string[]
}

export function formatUptime(uptime?: number) {
  if (uptime === undefined) {
    return "No data"
  }
  const hundredths = String(uptime % 100).padStart(2, "0")
  return uptime === 10_000
    ? "100%"
    : `${Math.floor(uptime / 100)}.${hundredths}%`
}

export function describeRange(days: Day[], range: Range) {
  const count = (isCounted: (day: Day) => boolean) =>
    days.filter(isCounted).length
  const unhealthy = count((day) => day.unhealthy > 0)
  const notRunning = count((day) => day.state === "not running")
  const noData = count((day) => day.state === "no data")
  const uptime = uptimeOf(days)
  return [
    `Last ${range} days`,
    uptime === undefined ? "no uptime" : `${formatUptime(uptime)} uptime`,
    unhealthy > 0 && `unhealthy on ${formatDays(unhealthy)}`,
    notRunning > 0 && `checker not running on ${formatDays(notRunning)}`,
    noData > 0 && `no data on ${formatDays(noData)}`,
  ]
    .filter(Boolean)
    .join(", ")
}

export function describeDay(
  day: Day,
  target: TargetHistory,
  now: number,
  old: boolean
): DayWords {
  const isToday = !old && now >= day.start && now < day.end
  const outages = outagesOn(day, target, now)
  const more = outages.length - mostOutages
  const completeFrom = Date.parse(target.complete_from)
  const isCut = day.unhealthy > 0 && day.start < completeFrom
  return {
    date: isToday ? "Today" : formatUtcWeekday(day.start),
    state: stateWords(day),
    outages: outages.slice(0, mostOutages).map((outage) => ({
      time: formatSpan(outage, day, old),
      result: outage.result,
      length: formatOutageLength(outage, now, old),
    })),
    notes: [
      more > 0 &&
        `${isCut ? "At least " : ""}${more} more ${more === 1 ? "outage" : "outages"}`,
      isCut &&
        `Outages before ${formatUtcDate(completeFrom)}, ${new Date(completeFrom).toISOString().slice(11, 19)} may be missing`,
    ].filter((note) => note !== false),
  }
}

export function sayDay(day: Day, { date, state, outages, notes }: DayWords) {
  return [
    [
      date,
      state,
      day.unhealthy > 0 && `unhealthy for ${formatLength(day.unhealthy)}`,
    ]
      .filter(Boolean)
      .join(", "),
    ...outages.map(
      ({ time, result, length }) => `${time}, ${result}, ${length}`
    ),
    ...notes,
  ].join(". ")
}

function stateWords(day: Day) {
  switch (day.state) {
    case "not running":
      return "Checker not running"
    case "no data":
      return "No data"
    default:
      return `${formatUptime(uptimeOf([day]))} uptime`
  }
}

function formatSpan({ from, to }: Outage, day: Day, old: boolean) {
  const start = formatMoment(Date.parse(from), day)
  if (to === undefined) {
    return `${old ? "from" : "since"} ${start}`
  }
  return `${start} to ${formatMoment(Date.parse(to), day)}`
}

function formatMoment(time: number, day: Day) {
  if (time === day.end) {
    return "24:00"
  }
  const clock = new Date(time).toISOString().slice(11, 16)
  return time >= day.start && time < day.end
    ? clock
    : `${formatUtcDate(time)}, ${clock}`
}

function formatOutageLength(outage: Outage, now: number, old: boolean) {
  const length = formatLength(lengthOf(outage, now))
  return old && outage.to === undefined ? `at least ${length}` : length
}

function formatLength(milliseconds: number) {
  const seconds = Math.floor(milliseconds / 1000)
  const minutes = Math.floor(seconds / 60)
  const hours = Math.floor(minutes / 60)
  const days = Math.floor(hours / 24)
  if (days > 0) {
    return joinParts(`${days}d`, hours % 24, "h")
  }
  if (hours > 0) {
    return joinParts(`${hours}h`, minutes % 60, "m")
  }
  return minutes > 0 ? `${minutes}m` : `${seconds}s`
}

function joinParts(first: string, rest: number, unit: string) {
  return rest > 0 ? `${first} ${rest}${unit}` : first
}

function formatDays(count: number) {
  return count === 1 ? "1 day" : `${count} days`
}
