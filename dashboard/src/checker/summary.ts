import type { Health, Target } from "@/targets"

export function summarize(targets: Target[]) {
  const total = targets.length
  const count = (health: Health) =>
    targets.filter((target) => target.health === health).length
  const unhealthy = count("unhealthy")
  const unknown = count("unknown")
  const noun = total === 1 ? "target" : "targets"

  if (total === 0) {
    return "No targets"
  }
  if (unhealthy > 0) {
    return `${unhealthy} of ${total} ${noun} unhealthy`
  }
  if (targets.every((target) => target.result === "PENDING")) {
    return `No results yet, ${total} ${noun} waiting`
  }
  if (unknown > 0) {
    return `${unknown} of ${total} ${noun} unknown`
  }
  return total === 1 ? "1 target healthy" : `All ${total} targets healthy`
}
