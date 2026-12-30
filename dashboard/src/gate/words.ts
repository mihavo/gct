import { formatLength } from "@/gate/durations"
import { filterRoutes, type HandlingFilter } from "@/gate/filters"
import { isForwarded } from "@/gate/groups"
import type {
  Answer,
  Checker,
  Reason,
  RequestHandling,
  Route,
  RouteHealth,
} from "@/gate/routes"
import { formatTime } from "@/times"

const reasons: Record<Reason, string> = {
  unhealthy: "unhealthy",
  breaker_open: "breaker open",
}

export const filterWords: Record<HandlingFilter, string> = {
  turned_away: "turned away",
  testing: "testing",
  forwarded: "forwarded",
}

const intervals: Record<number, string> = {
  1000: "second",
  60_000: "minute",
  3_600_000: "hour",
}

export function summarize(routes: Route[], old: boolean) {
  const total = routes.length
  const turnedAway = filterRoutes(routes, "turned_away").length
  const be = (amount: number) =>
    amount === 1 ? (old ? "was" : "is") : old ? "were" : "are"

  if (total === 0) {
    return "No routes"
  }
  if (turnedAway > 0) {
    return `${turnedAway} of ${total} ${total === 1 ? "route" : "routes"} ${be(turnedAway)} turning requests away`
  }
  if (routes.every(isForwarded)) {
    return `${total === 1 ? "1 route" : `All ${total} routes`} ${be(total)} forwarding requests`
  }
  return `No routes ${be(0)} turning requests away`
}

export function describeNoMatch(filter: HandlingFilter, old: boolean) {
  const doing = {
    turned_away: "turning requests away",
    testing: "testing",
    forwarded: "forwarding requests",
  }[filter]
  return `No routes ${old ? "were" : "are"} ${doing}`
}

export function describeHandling(
  { handling, reason }: RequestHandling,
  old: boolean
) {
  switch (handling) {
    case "forwarded":
      return old ? "Was forwarded" : "Forwarded"
    case "turned_away":
      return `${old ? "Was turned away" : "Turned away"}: ${reasons[reason]}`
    case "testing":
      return old ? "Was testing" : "Testing"
    case "ready_to_test":
      return old ? "Was ready to test" : "Ready to test"
  }
}

export function describeHealth(
  health: RouteHealth,
  checker: Checker,
  old: boolean
) {
  if (checker === "not_used") {
    return old ? "was not used" : "not used"
  }
  if (health === "no_target") {
    return old ? "had no target" : "no target"
  }
  return old ? `was ${health}` : health
}

export function describeBreaker(
  route: Route,
  timeLeft: number | undefined,
  old: boolean
) {
  const { breaker, settings } = route
  const value =
    breaker.state === "closed"
      ? describeFailures(breaker.failed_in_a_row, settings)
      : breaker.state === "open" && old
        ? describeOpening(breaker.opened_at)
        : timeLeft === undefined
          ? undefined
          : describeTimeLeft(timeLeft)
  const state = describeBreakerState(route, old)
  return value === undefined ? state : `${state}, ${value}`
}

export function describeBreakerState({ breaker }: Route, old: boolean) {
  return old ? `was ${breaker.state}` : breaker.state
}

export function describeFailures(
  failed: number,
  { breaker_failure_threshold }: Route["settings"]
) {
  return `${failed} of ${breaker_failure_threshold}`
}

export function describeOpening(openedAt: string) {
  return `opened at ${formatTime(Date.parse(openedAt))}`
}

export function describeTimeLeft(milliseconds: number) {
  return milliseconds < 1000
    ? "less than 1s left"
    : `${formatLength(Math.floor(milliseconds / 1000) * 1000)} left`
}

export function describeRateLimit({
  bucket_size,
  refill_tokens,
  refill_per_ms,
}: Answer["rate_limit"]) {
  const interval = intervals[refill_per_ms] ?? formatLength(refill_per_ms)
  return `Burst of ${bucket_size}, then ${refill_tokens} per ${interval}`
}

export function describeThreshold(failures: number) {
  return failures === 1 ? "1 failure" : `${failures} failures in a row`
}

export function lowerFirst(text: string) {
  return text.charAt(0).toLowerCase() + text.slice(1)
}

export function upperFirst(text: string) {
  return text.charAt(0).toUpperCase() + text.slice(1)
}
