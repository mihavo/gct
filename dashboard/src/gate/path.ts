import type { Checker, Route } from "@/gate/routes"
import {
  describeBreakerState,
  describeHandling,
  describeHealth,
  lowerFirst,
} from "@/gate/words"

export type StepLook =
  | "neutral"
  | "passed"
  | "stopped"
  | "testing"
  | "ready"
  | "not reached"

export type Step = {
  name: string
  look: StepLook
  shown?: string
  spoken?: string
}

export function requestPath(
  route: Route,
  checker: Checker,
  old: boolean
): Step[] {
  const passed = old ? "was passed" : "passed"
  const stopped = old ? "requests stopped here" : "requests stop here"
  const notReached = {
    look: "not reached",
    spoken: old ? "was not reached" : "not reached",
  } as const
  const stopsAtHealth = route.reason === "unhealthy"

  function health(): Omit<Step, "name"> {
    const shown = describeHealth(route.health, checker, old)
    if (stopsAtHealth) {
      return { look: "stopped", shown, spoken: stopped }
    }
    return checker === "not_used"
      ? { look: "neutral", shown }
      : { look: "passed", shown, spoken: passed }
  }

  function breaker(): Omit<Step, "name"> {
    const shown = describeBreakerState(route, old)
    switch (route.handling) {
      case "turned_away":
        return stopsAtHealth
          ? notReached
          : { look: "stopped", shown, spoken: stopped }
      case "testing":
        return { look: "testing", shown }
      case "ready_to_test":
        return { look: "ready", shown: lowerFirst(describeHandling(route, old)) }
      case "forwarded":
        return { look: "passed", shown, spoken: passed }
    }
  }

  function upstream(): Omit<Step, "name"> {
    switch (route.handling) {
      case "turned_away":
        return notReached
      case "testing":
        return { look: "testing", shown: "one request" }
      case "ready_to_test":
        return { ...notReached, spoken: `${notReached.spoken} yet` }
      case "forwarded":
        return { look: "passed", spoken: old ? "was reached" : "reached" }
    }
  }

  return [
    {
      name: "Rate limit",
      look: "neutral",
      spoken: old ? "depended on the caller" : "depends on the caller",
    },
    { name: "Route", look: "passed", shown: route.prefix, spoken: passed },
    { name: "Health", ...health() },
    { name: "Breaker", ...breaker() },
    { name: "Upstream", ...upstream() },
  ]
}
