import { isForwarded } from "@/gate/groups"
import type {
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

export function summarize(routes: Route[], old: boolean) {
  const total = routes.length
  const turnedAway = routes.filter(
    ({ handling }) => handling === "turned_away"
  ).length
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
  { breaker, settings }: Route,
  timeLeft: number | undefined,
  old: boolean
) {
  const was = old ? "was " : ""
  switch (breaker.state) {
    case "closed":
      return `${was}closed, ${breaker.failed_in_a_row} of ${settings.breaker_failure_threshold}`
    case "half-open":
      return `${was}half-open`
    case "open":
      if (old) {
        return `was open, opened at ${formatTime(Date.parse(breaker.opened_at))}`
      }
      return timeLeft === undefined
        ? "open"
        : `open, ${formatTimeLeft(timeLeft)}`
  }
}

function formatTimeLeft(milliseconds: number) {
  if (milliseconds < 1000) {
    return "less than 1s left"
  }
  const seconds = Math.floor(milliseconds / 1000)
  const parts = [
    [Math.floor(seconds / 3600), "h"],
    [Math.floor(seconds / 60) % 60, "m"],
    [seconds % 60, "s"],
  ] as const
  const shown = parts
    .filter(([amount]) => amount > 0)
    .map(([amount, unit]) => `${amount}${unit}`)
  return `${shown.join(" ")} left`
}
