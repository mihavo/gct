import { useId, useState } from "react"
import { groupTargets } from "@/checker/groups"
import { HealthFilters } from "@/checker/HealthFilters"
import type { StateWithRows } from "@/checker/pageState"
import { ResultBadge } from "@/checker/ResultBadge"
import { StatusSquares } from "@/checker/StatusSquares"
import { HealthShape } from "@/components/icons"
import {
  RowButton,
  RowGroup,
  RowList,
  useLostFocus,
  useRows,
  type Rows,
} from "@/components/RowList"
import type { Health, Target } from "@/targets"
import { formatDuration } from "@/times"

type RowProps = {
  selected?: Target
  old: boolean
  when: (time: number) => string
}

export function TargetList({
  targets,
  stateName,
  onSelect,
  ...props
}: {
  targets: Target[]
  stateName: StateWithRows["name"]
  onSelect: (name: string) => void
} & RowProps) {
  const { selected, old } = props
  const [filter, setFilter] = useState<Health>()
  const groups = groupTargets(
    targets.filter(({ health }) => !filter || health === filter)
  )
  const rows = useRows({
    groups: groups.map(({ title, targets }) => ({
      title,
      names: targets.map(({ name }) => name),
    })),
    selected: selected?.name,
    layout: `${targets.length} ${stateName}`,
    onSelect,
  })

  function changeFilter(health?: Health) {
    if (health !== filter) {
      rows.list.current!.scrollTop = 0
      setFilter(health)
    }
  }

  return (
    <div className="flex min-w-0 flex-1 flex-col border-r">
      <div className="flex min-h-[57px] shrink-0 flex-wrap items-center gap-x-5 gap-y-2.5 border-b px-4 py-[13px]">
        <StatusSquares
          targets={targets}
          selected={selected}
          filter={filter}
          old={old}
          onPick={rows.pick}
        />
        <HealthFilters
          targets={targets}
          filter={filter}
          old={old}
          onFilter={changeFilter}
        />
      </div>
      <RowList label="Targets" rows={rows}>
        {groups.map((group) => (
          <RowGroup key={group.title} title={old ? group.oldTitle : group.title}>
            {group.targets.map((target) => (
              <TargetRow
                key={target.name}
                target={target}
                rows={rows}
                {...props}
              />
            ))}
          </RowGroup>
        ))}
        {filter && targets.length > 0 && groups.length === 0 && (
          <NoMatch
            filter={filter}
            old={old}
            rows={rows}
            onShowAll={() => changeFilter(undefined)}
          />
        )}
      </RowList>
    </div>
  )
}

function NoMatch({
  filter,
  old,
  rows,
  onShowAll,
}: {
  filter: Health
  old: boolean
  rows: Rows
  onShowAll: () => void
}) {
  return (
    <div className="flex flex-col items-start gap-[3px] px-2 py-[22px]">
      <p className="font-semibold">
        {old ? `No targets were ${filter}` : `No ${filter} targets`}
      </p>
      <button
        ref={useLostFocus(rows)}
        type="button"
        onClick={onShowAll}
        className="min-h-7 rounded-sm font-medium text-ring"
      >
        Show all targets
      </button>
    </div>
  )
}

function TargetRow({
  target,
  selected,
  rows,
  old,
  when,
}: { target: Target; rows: Rows } & RowProps) {
  const { name, health, result, status, duration_ms, probed_at } = target
  const isSelected = target === selected
  const id = useId()

  return (
    <li
      className={`relative grid h-9 grid-cols-[12px_minmax(0,1.5fr)_minmax(0,1fr)_96px_96px] items-center gap-2.5 rounded-[7px] px-2 ${isSelected ? "bg-accent" : "hover:bg-hover"}`}
    >
      <HealthShape health={health} old={old} />
      <span id={`${id}-health`} className="sr-only">
        {old ? `was ${health}` : health}
      </span>
      <RowButton
        id={`${id}-name`}
        name={name}
        isSelected={isSelected}
        rows={rows}
        aria-labelledby={`${id}-name ${id}-health ${id}-result`}
        aria-describedby={`${id}-duration ${id}-time`}
      />
      <ResultBadge
        id={`${id}-result`}
        result={result}
        status={status}
        old={old}
      />
      <span
        id={`${id}-duration`}
        className="text-right text-xs text-muted-foreground"
      >
        {formatDuration(duration_ms)}
      </span>
      <span
        id={`${id}-time`}
        className="text-right text-xs text-muted-foreground"
      >
        {probed_at === undefined ? "-" : when(Date.parse(probed_at))}
      </span>
    </li>
  )
}
