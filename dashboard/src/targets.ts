import { fetchAnswer, isObject, isTime } from "@/answer"

const healths = ["healthy", "unhealthy", "unknown"] as const
const resultsWithStatus: unknown[] = ["OK", "FAIL"]

export type Health = (typeof healths)[number]

export type Target = {
  name: string
  health: Health
  result: string
  status?: number
  duration_ms?: number
  failed_in_a_row: number
  probed_at?: string
}

export type Answer = {
  now: string
  stale: boolean
  failure_threshold: number
  targets: Target[]
}

export function fetchTargets(signal: AbortSignal) {
  return fetchAnswer("/api/targets", isAnswer, signal)
}

function isAnswer(value: unknown): value is Answer {
  return (
    isObject(value) &&
    isTime(value.now) &&
    typeof value.stale === "boolean" &&
    typeof value.failure_threshold === "number" &&
    Array.isArray(value.targets) &&
    value.targets.every(isTarget)
  )
}

function isTarget(value: unknown): value is Target {
  return (
    isObject(value) &&
    typeof value.name === "string" &&
    healths.some((health) => health === value.health) &&
    typeof value.result === "string" &&
    typeof value.failed_in_a_row === "number" &&
    (typeof value.status === "number" ||
      (value.status === undefined &&
        !resultsWithStatus.includes(value.result))) &&
    ((value.result === "PENDING" &&
      value.duration_ms === undefined &&
      value.probed_at === undefined) ||
      (typeof value.duration_ms === "number" && isTime(value.probed_at)))
  )
}
