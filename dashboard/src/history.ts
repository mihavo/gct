import { fetchAnswer, isObject, isTime } from "@/answer"

export const dayLength = 24 * 60 * 60_000

const utcDay = /^\d{4}-\d{2}-\d{2}$/

export type Period = { from: string; to: string }

export type Outage = { from: string; to?: string; result: string }

export type DayTotal = { day: string; healthy_ms: number; unhealthy_ms: number }

export type TargetHistory = {
  name: string
  complete_from: string
  days: DayTotal[]
  outages: Outage[]
  no_data: Period[]
}

export type History = {
  now: string
  available: true
  kept_from: string
  running: Period[]
  targets: TargetHistory[]
}

export type HistoryAnswer = { now: string; available: false } | History

export function fetchHistory(signal: AbortSignal) {
  return fetchAnswer("/api/history", isAnswer, signal)
}

function isAnswer(value: unknown): value is HistoryAnswer {
  return (
    isObject(value) &&
    isTime(value.now) &&
    (value.available === false ||
      (value.available === true &&
        isTime(value.kept_from) &&
        isListOf(value.running, isPeriod) &&
        isListOf(value.targets, isTargetHistory)))
  )
}

function isListOf(value: unknown, isItem: (item: unknown) => boolean) {
  return Array.isArray(value) && value.every(isItem)
}

function isTargetHistory(value: unknown) {
  return (
    isObject(value) &&
    typeof value.name === "string" &&
    isTime(value.complete_from) &&
    isListOf(value.days, isDayTotal) &&
    isListOf(value.outages, isOutage) &&
    isListOf(value.no_data, isPeriod)
  )
}

function isDayTotal(value: unknown) {
  return (
    isObject(value) &&
    isDay(value.day) &&
    isLength(value.healthy_ms) &&
    isLength(value.unhealthy_ms)
  )
}

function isDay(value: unknown) {
  if (typeof value !== "string" || !utcDay.test(value)) {
    return false
  }
  const start = Date.parse(value)
  return (
    !Number.isNaN(start) && new Date(start).toISOString().startsWith(value)
  )
}

function isOutage(value: unknown) {
  return (
    isObject(value) &&
    isTime(value.from) &&
    (value.to === undefined || isTime(value.to)) &&
    typeof value.result === "string"
  )
}

function isPeriod(value: unknown) {
  return isObject(value) && isTime(value.from) && isTime(value.to)
}

function isLength(value: unknown) {
  return typeof value === "number" && value >= 0 && value <= dayLength
}
