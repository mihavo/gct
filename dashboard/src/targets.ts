const healths = ["healthy", "unhealthy", "unknown"] as const
const resultsWithStatus: unknown[] = ["OK", "FAIL"]
const utcTime = /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d+)?Z$/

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

export async function fetchTargets(signal: AbortSignal): Promise<Answer> {
  const response = await fetch("/api/targets", {
    signal,
    cache: "no-store",
  })
  if (!response.ok) {
    throw new Error(`the dashboard server answered ${response.status}`)
  }
  const answer: unknown = await response.json()
  if (!isAnswer(answer)) {
    throw new Error("the answer isn't valid")
  }
  return answer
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

function isObject(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null
}

function isTime(value: unknown) {
  return (
    typeof value === "string" &&
    utcTime.test(value) &&
    !Number.isNaN(Date.parse(value))
  )
}
