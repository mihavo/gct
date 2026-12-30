import { countTargets } from "@/checker/summary"
import { Filters } from "@/components/Filters"
import { HealthShape } from "@/components/icons"
import type { Health, Target } from "@/targets"

const healths = ["unhealthy", "unknown", "healthy"] as const

type HealthFiltersProps = {
  targets: Target[]
  filter?: Health
  old: boolean
  onFilter: (filter?: Health) => void
}

export function HealthFilters({ targets, ...props }: HealthFiltersProps) {
  return (
    <Filters
      label="Filter by health"
      options={healths.map((health) => ({
        value: health,
        word: health,
        count: countTargets(targets, health),
        icon: <HealthShape health={health} old={props.old} />,
      }))}
      total={targets.length}
      {...props}
    />
  )
}
