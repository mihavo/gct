import type { Health, Target } from "@/targets"

export function countTargets(targets: Target[], health: Health) {
  return targets.filter((target) => target.health === health).length
}

export function summarize(targets: Target[], old: boolean) {
  const total = targets.length
  const unhealthy = countTargets(targets, "unhealthy")
  const unknown = countTargets(targets, "unknown")
  const noun = total === 1 ? "target" : "targets"
  const say = (amount: number, state: string) =>
    old ? `${amount === 1 ? "was" : "were"} ${state}` : state

  if (total === 0) {
    return "No targets"
  }
  if (unhealthy > 0) {
    return `${unhealthy} of ${total} ${noun} ${say(unhealthy, "unhealthy")}`
  }
  if (targets.every((target) => target.result === "PENDING")) {
    return `No results${old ? "" : " yet"}, ${total} ${noun} ${say(total, "waiting")}`
  }
  if (unknown > 0) {
    return `${unknown} of ${total} ${noun} ${say(unknown, "unknown")}`
  }
  return `${total === 1 ? "1 target" : `All ${total} targets`} ${say(total, "healthy")}`
}
