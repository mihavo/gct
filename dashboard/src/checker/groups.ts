import type { Target } from "@/targets"

const groups = [
  { title: "Needs attention", oldTitle: "Needed attention" },
  { title: "Not probed yet", oldTitle: "Not probed yet" },
  { title: "Healthy", oldTitle: "Were healthy" },
] as const

type Title = (typeof groups)[number]["title"]

const byName = new Intl.Collator("en", { numeric: true })

export function groupTargets(targets: Target[]) {
  const sorted = targets.toSorted(
    (a, b) => urgency(a) - urgency(b) || byName.compare(a.name, b.name)
  )
  return groups
    .map((group) => ({
      ...group,
      targets: sorted.filter((target) => groupOf(target) === group.title),
    }))
    .filter((group) => group.targets.length > 0)
}

function groupOf({ health, result }: Target): Title {
  if (health === "healthy") {
    return "Healthy"
  }
  return health === "unknown" && result === "PENDING"
    ? "Not probed yet"
    : "Needs attention"
}

function urgency({ health, result }: Target) {
  if (health === "healthy") {
    return result === "OK" ? 3 : 2
  }
  return health === "unhealthy" ? 0 : 1
}
