import { useId } from "react"
import { groupTargets } from "@/checker/groups"
import { HealthShape } from "@/components/icons"
import { Badge } from "@/components/ui/badge"
import type { Target } from "@/targets"

export function TargetList({ targets }: { targets: Target[] }) {
  return (
    <section
      aria-label="Targets"
      tabIndex={0}
      className="min-w-0 flex-1 overflow-y-auto border-r px-2 pb-3 [scrollbar-color:var(--border)_transparent] [scrollbar-width:thin]"
    >
      {groupTargets(targets).map((group) => (
        <TargetGroup key={group.title} {...group} />
      ))}
    </section>
  )
}

function TargetGroup({ title, targets }: { title: string; targets: Target[] }) {
  const titleId = useId()
  return (
    <>
      <h2
        id={titleId}
        className="px-2 pt-2.5 pb-1.5 text-xs font-medium text-muted-foreground"
      >
        {title}
      </h2>
      <ul role="list" aria-labelledby={titleId}>
        {targets.map((target) => (
          <TargetRow key={target.name} target={target} />
        ))}
      </ul>
    </>
  )
}

function TargetRow({ target }: { target: Target }) {
  const { name, health, result, status, duration_ms } = target
  return (
    <li className="relative grid h-9 grid-cols-[12px_minmax(0,1.5fr)_minmax(0,1fr)_96px_96px] items-center gap-2.5 px-2">
      <HealthShape health={health} />
      <span className="sr-only">{health}</span>
      <span className="truncate font-medium" title={name}>
        {name}
      </span>
      <Badge variant={resultVariant(result)}>
        {status === undefined ? result : `${result} ${status}`}
      </Badge>
      <span className="text-right text-xs text-muted-foreground">
        {formatDuration(duration_ms)}
      </span>
    </li>
  )
}

function resultVariant(result: string) {
  if (result === "OK") {
    return "ghost"
  }
  return result === "PENDING" ? "outline" : "secondary"
}

function formatDuration(milliseconds?: number) {
  if (milliseconds === undefined) {
    return "-"
  }
  return milliseconds < 1000
    ? `${milliseconds}ms`
    : `${(milliseconds / 1000).toFixed(1)}s`
}
