import { fetchAnswer, isObject, isTime } from "@/answer"

const handlings = [
  "forwarded",
  "turned_away",
  "testing",
  "ready_to_test",
] as const
const reasons = ["unhealthy", "breaker_open"] as const
const healths = ["healthy", "unhealthy", "unknown", "no_target"] as const
const checkers = ["fresh", "lost", "not_used"] as const

export type Reason = (typeof reasons)[number]

export type RouteHealth = (typeof healths)[number]

export type Checker = (typeof checkers)[number]

export type RequestHandling =
  | {
      handling: Exclude<(typeof handlings)[number], "turned_away">
      reason?: undefined
    }
  | { handling: "turned_away"; reason: Reason }

export type Breaker =
  | { state: "closed"; failed_in_a_row: number }
  | { state: "open"; opened_at: string }
  | { state: "half-open" }

export type Route = RequestHandling & {
  name: string
  prefix: string
  health: RouteHealth
  breaker: Breaker
  settings: {
    upstream_timeout_ms: number
    retries: number
    retry_delay_ms: number
    breaker_failure_threshold: number
    breaker_open_ms: number
  }
}

export type Answer = {
  now: string
  checker: Checker
  rate_limit: {
    bucket_size: number
    refill_tokens: number
    refill_per_ms: number
  }
  routes: Route[]
}

export function fetchRoutes(signal: AbortSignal) {
  return fetchAnswer("/api/routes", isAnswer, signal)
}

function isAnswer(value: unknown): value is Answer {
  return (
    isObject(value) &&
    isTime(value.now) &&
    isOneOf(checkers, value.checker) &&
    hasNumbers(value.rate_limit, [
      "bucket_size",
      "refill_tokens",
      "refill_per_ms",
    ]) &&
    Array.isArray(value.routes) &&
    value.routes.every(isRoute)
  )
}

function isRoute(value: unknown): value is Route {
  return (
    isObject(value) &&
    typeof value.name === "string" &&
    typeof value.prefix === "string" &&
    isOneOf(handlings, value.handling) &&
    (value.handling === "turned_away"
      ? isOneOf(reasons, value.reason)
      : value.reason === undefined) &&
    isOneOf(healths, value.health) &&
    isBreaker(value.breaker) &&
    hasNumbers(value.settings, [
      "upstream_timeout_ms",
      "retries",
      "retry_delay_ms",
      "breaker_failure_threshold",
      "breaker_open_ms",
    ])
  )
}

function isBreaker(value: unknown): value is Breaker {
  if (!isObject(value)) {
    return false
  }
  const { state, failed_in_a_row, opened_at } = value
  switch (state) {
    case "closed":
      return typeof failed_in_a_row === "number" && opened_at === undefined
    case "open":
      return failed_in_a_row === undefined && isTime(opened_at)
    case "half-open":
      return failed_in_a_row === undefined && opened_at === undefined
    default:
      return false
  }
}

function isOneOf(words: readonly string[], value: unknown) {
  return words.some((word) => word === value)
}

function hasNumbers(value: unknown, keys: string[]) {
  return isObject(value) && keys.every((key) => typeof value[key] === "number")
}
