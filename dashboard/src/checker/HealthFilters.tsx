import type { ReactNode } from "react"
import { countTargets } from "@/checker/summary"
import { HealthShape } from "@/components/icons"
import type { Health, Target } from "@/targets"

const healths = ["unhealthy", "unknown", "healthy"] as const

type HealthFiltersProps = {
  targets: Target[]
  filter?: Health
  old: boolean
  onFilter: (filter?: Health) => void
}

export function HealthFilters({
  targets,
  filter,
  old,
  onFilter,
}: HealthFiltersProps) {
  const total = targets.length
  return (
    <div
      role="group"
      aria-label="Filter by health"
      className="flex gap-0.5 rounded-lg bg-secondary p-0.5"
    >
      <Filter
        count={total}
        total={total}
        active={!filter}
        onClick={() => onFilter(undefined)}
      >
        All
      </Filter>
      {healths.map((health) => {
        const count = countTargets(targets, health)
        return (
          <Filter
            key={health}
            icon={<HealthShape health={health} old={old} />}
            count={count}
            total={total}
            active={filter === health}
            onClick={() => onFilter(filter === health ? undefined : health)}
          >
            {old && (
              <span className="sr-only">{count === 1 ? "was " : "were "}</span>
            )}
            {health}
          </Filter>
        )
      })}
    </div>
  )
}

function Filter({
  icon,
  count,
  total,
  active,
  onClick,
  children,
}: {
  icon?: ReactNode
  count: number
  total: number
  active: boolean
  onClick: () => void
  children: ReactNode
}) {
  return (
    <button
      type="button"
      aria-pressed={active}
      onClick={onClick}
      className={`flex h-6 items-center gap-[5px] rounded-md px-[9px] text-xs whitespace-nowrap ${active ? "bg-active font-medium shadow-xs ring ring-border dark:shadow-none dark:ring-0" : "text-muted-foreground hover:text-foreground"}`}
    >
      {icon}
      <span
        className="text-right font-medium text-foreground"
        style={{ minWidth: `${String(total).length}ch` }}
      >
        {count}
      </span>{" "}
      <span>{children}</span>
    </button>
  )
}
