import type { Target } from "@/targets"

const groups = [
  { title: "Needs attention", oldTitle: "Needed attention" },
  { title: "Not probed yet", oldTitle: "Not probed yet" },
  { title: "Healthy", oldTitle: "Were healthy" },
] as const

type Title = (typeof groups)[number]["title"]

const collator = new Intl.Collator("en", { numeric: true })

export function byName(a: Target, b: Target) {
  return collator.compare(a.name, b.name)
}

export function groupTargets(targets: Target[]) {
  const sorted = targets.toSorted(
    (a, b) => urgency(a) - urgency(b) || byName(a, b)
  )
  return groups
    .map((group) => ({
      ...group,
      targets: sorted.filter((target) => groupOf(target) === group.title),
    }))
    .filter((group) => group.targets.length > 0)
}

export function notProbedYet({ health, result }: Target) {
  return health === "unknown" && result === "PENDING"
}

function groupOf(target: Target): Title {
  if (target.health === "healthy") {
    return "Healthy"
  }
  return notProbedYet(target) ? "Not probed yet" : "Needs attention"
}

function urgency({ health, result }: Target) {
  if (health === "healthy") {
    return result === "OK" ? 3 : 2
  }
  return health === "unhealthy" ? 0 : 1
}
