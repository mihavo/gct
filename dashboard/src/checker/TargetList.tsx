import { useId } from "react"
import { groupTargets } from "@/checker/groups"
import { HealthShape } from "@/components/icons"
import { Badge } from "@/components/ui/badge"
import type { Target } from "@/targets"

type RowTexts = { old: boolean; when: (time: number) => string }

export function TargetList({
  targets,
  ...texts
}: { targets: Target[] } & RowTexts) {
  return (
    <section
      aria-label="Targets"
      tabIndex={0}
      className="min-w-0 flex-1 overflow-y-auto border-r px-2 pb-3 [scrollbar-color:var(--border)_transparent] [scrollbar-width:thin]"
    >
      {groupTargets(targets).map((group) => (
        <TargetGroup
          key={group.title}
          title={texts.old ? group.oldTitle : group.title}
          targets={group.targets}
          {...texts}
        />
      ))}
    </section>
  )
}

function TargetGroup({
  title,
  targets,
  ...texts
}: { title: string; targets: Target[] } & RowTexts) {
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
          <TargetRow key={target.name} target={target} {...texts} />
        ))}
      </ul>
    </>
  )
}

function TargetRow({ target, old, when }: { target: Target } & RowTexts) {
  const { name, health, result, status, duration_ms, probed_at } = target
  return (
    <li className="relative grid h-9 grid-cols-[12px_minmax(0,1.5fr)_minmax(0,1fr)_96px_96px] items-center gap-2.5 px-2">
      <HealthShape health={health} old={old} />
      <span className="sr-only">{old ? `was ${health}` : health}</span>
      <span className="truncate font-medium" title={name}>
        {name}
      </span>
      <Badge variant={resultVariant(result, old)}>
        {status === undefined ? result : `${result} ${status}`}
      </Badge>
      <span className="text-right text-xs text-muted-foreground">
        {formatDuration(duration_ms)}
      </span>
      <span className="text-right text-xs text-muted-foreground">
        {probed_at === undefined ? "-" : when(Date.parse(probed_at))}
      </span>
    </li>
  )
}

function resultVariant(result: string, old: boolean) {
  if (result === "OK") {
    return "ghost"
  }
  if (result === "PENDING") {
    return "outline"
  }
  return old ? "old" : "secondary"
}

function formatDuration(milliseconds?: number) {
  if (milliseconds === undefined) {
    return "-"
  }
  return milliseconds < 1000
    ? `${milliseconds}ms`
    : `${(milliseconds / 1000).toFixed(1)}s`
}
