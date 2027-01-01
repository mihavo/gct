import {
  useCallback,
  useId,
  type Dispatch,
  type SetStateAction,
} from "react"
import { groupTargets } from "@/checker/groups"
import { HealthFilters } from "@/checker/HealthFilters"
import type { StateWithRows } from "@/checker/pageState"
import { ResultBadge } from "@/checker/ResultBadge"
import { StatusSquares } from "@/checker/StatusSquares"
import {
  createFilter,
  noFilter,
  type TargetFilter,
} from "@/checker/targetFilter"
import { NoMatch, Toolbar } from "@/components/Filters"
import { HealthShape } from "@/components/icons"
import {
  RowButton,
  RowGroup,
  RowList,
  useRows,
  type Rows,
} from "@/components/RowList"
import { SearchField } from "@/components/SearchField"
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
  filter,
  onFilter,
  onSelect,
  ...props
}: {
  targets: Target[]
  stateName: StateWithRows["name"]
  filter: TargetFilter
  onFilter: Dispatch<SetStateAction<TargetFilter>>
  onSelect: (name: string) => void
} & RowProps) {
  const { selected, old } = props
  const isShown = createFilter(filter)
  const groups = groupTargets(targets.filter(isShown))
  const rows = useRows({
    groups: groups.map(({ title, targets }) => ({
      title,
      names: targets.map(({ name }) => name),
    })),
    selected: selected?.name,
    layout: `${targets.length} ${stateName}`,
    onSelect,
  })
  const { list } = rows

  const changeFilter = useCallback(
    (changes: Partial<TargetFilter>) => {
      list.current!.scrollTop = 0
      onFilter((filter) => ({ ...filter, ...changes }))
    },
    [list, onFilter]
  )

  const search = useCallback(
    (text: string) => changeFilter({ text }),
    [changeFilter]
  )

  function changeHealth(health?: Health) {
    if (health !== filter.health) {
      changeFilter({ health })
    }
  }

  return (
    <div className="flex min-w-0 flex-1 flex-col border-r">
      <Toolbar>
        <StatusSquares
          targets={targets}
          selected={selected}
          isShown={isShown}
          old={old}
          onPick={rows.pick}
        />
        <HealthFilters
          targets={targets}
          filter={filter.health}
          old={old}
          onFilter={changeHealth}
        />
        <SearchField
          label="Search targets"
          text={filter.text}
          onChange={search}
          className="ml-auto max-w-[200px] min-w-[140px] flex-1"
        />
      </Toolbar>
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
        {targets.length > 0 && groups.length === 0 && (
          <NoMatch
            text={<WhyNoMatch {...filter} old={old} />}
            showAll="Show all targets"
            rows={rows}
            onShowAll={() => changeFilter(noFilter)}
          />
        )}
      </RowList>
    </div>
  )
}

function WhyNoMatch({ text, health, old }: TargetFilter & { old: boolean }) {
  const searched = text.trim()
  if (!searched) {
    return old ? `No targets were ${health}` : `No ${health} targets`
  }
  const quoted = (
    <>
      "<bdi>{searched}</bdi>"
    </>
  )
  return (
    <span className="wrap-anywhere">
      {health && old ? (
        <>
          No targets matching {quoted} were {health}
        </>
      ) : (
        <>
          No {health && `${health} `}targets match {quoted}
        </>
      )}
    </span>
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
