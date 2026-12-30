import { useId, type ReactNode } from "react"
import { NoMatch, Toolbar } from "@/components/Filters"
import {
  RowButton,
  RowGroup,
  RowList,
  useRows,
  type Rows,
} from "@/components/RowList"
import { filterRoutes, type HandlingFilter } from "@/gate/filters"
import { groupRoutes, isForwarded } from "@/gate/groups"
import { HandlingFilters } from "@/gate/HandlingFilters"
import { HandlingSquares } from "@/gate/HandlingSquares"
import {
  BreakerIcon,
  handlingColor,
  HandlingIcon,
  RouteHealthShape,
} from "@/gate/icons"
import type { StateWithRows } from "@/gate/pageState"
import type { Checker, Route } from "@/gate/routes"
import {
  describeBreaker,
  describeHandling,
  describeHealth,
  describeNoMatch,
} from "@/gate/words"

const columns =
  "grid grid-cols-[16px_minmax(0,1.87fr)_minmax(106px,1fr)_minmax(208px,1.25fr)] gap-x-3 px-2"

type RowProps = {
  selected?: Route
  checker: Checker
  old: boolean
  timeLeft: (route: Route) => number | undefined
}

export function RouteList({
  routes,
  stateName,
  filter,
  onFilter,
  onSelect,
  children,
  ...props
}: {
  routes: Route[]
  stateName: StateWithRows["name"]
  filter?: HandlingFilter
  onFilter: (filter?: HandlingFilter) => void
  onSelect: (name: string) => void
  children: ReactNode
} & RowProps) {
  const headId = useId()
  const { selected, old } = props
  const groups = groupRoutes(filterRoutes(routes, filter))
  const noMatch = routes.length > 0 && groups.length === 0 ? filter : undefined
  const rows = useRows({
    groups: groups.map(({ title, routes }) => ({
      title,
      names: routes.map(({ name }) => name),
    })),
    selected: selected?.name,
    layout: `${routes.length} ${stateName} ${props.checker}`,
    onSelect,
  })

  function changeFilter(next?: HandlingFilter) {
    if (next !== filter) {
      rows.list.current!.scrollTop = 0
      onFilter(next)
    }
  }

  return (
    <>
      {routes.length > 0 && (
        <Toolbar>
          <HandlingSquares
            routes={routes}
            selected={selected}
            filter={filter}
            old={old}
            onPick={rows.pick}
          />
          <HandlingFilters
            routes={routes}
            filter={filter}
            old={old}
            onFilter={changeFilter}
          />
        </Toolbar>
      )}
      <div className="flex min-h-0 flex-1">
        <div className="flex min-h-0 min-w-0 flex-1 flex-col">
          {!noMatch && (
            <div className="shrink-0 overflow-hidden border-b px-2 [scrollbar-gutter:stable] [scrollbar-width:thin]">
              <div
                className={`${columns} h-[31px] items-center text-xs text-muted-foreground`}
              >
                <span className="col-start-2">Route</span>
                <span id={`${headId}-health`}>Health</span>
                <span id={`${headId}-breaker`}>Breaker</span>
              </div>
            </div>
          )}
          <RowList label="Routes" rows={rows} className="[scrollbar-gutter:stable]">
            {groups.map((group) => (
              <RowGroup
                key={group.title}
                title={old ? group.oldTitle : group.title}
              >
                {group.routes.map((route) => (
                  <RouteRow
                    key={route.name}
                    route={route}
                    rows={rows}
                    headId={headId}
                    {...props}
                  />
                ))}
              </RowGroup>
            ))}
            {noMatch && (
              <NoMatch
                text={describeNoMatch(noMatch, old)}
                showAll="Show all routes"
                rows={rows}
                onShowAll={() => changeFilter(undefined)}
              />
            )}
          </RowList>
        </div>
        {children}
      </div>
    </>
  )
}

function RouteRow({
  route,
  selected,
  checker,
  old,
  timeLeft,
  rows,
  headId,
}: { route: Route; rows: Rows; headId: string } & RowProps) {
  const { name, prefix, handling, health, breaker } = route
  const id = useId()
  const isSelected = route === selected
  const forwarded = isForwarded(route)
  return (
    <li
      className={`relative ${columns} items-center rounded-[7px] ${forwarded ? "h-9" : "h-[54px]"} ${isSelected ? "bg-accent" : "hover:bg-hover"}`}
    >
      <span className={handlingColor(handling, old)}>
        <HandlingIcon handling={handling} />
      </span>
      <div>
        <p className="flex items-baseline gap-2">
          <RowButton
            id={`${id}-name`}
            name={name}
            isSelected={isSelected}
            rows={rows}
            aria-labelledby={`${id}-name ${id}-handling`}
            aria-describedby={`${id}-prefix ${headId}-health ${id}-health ${headId}-breaker ${id}-breaker`}
          />
          <span
            id={`${id}-prefix`}
            className="flex-1 truncate text-xs text-muted-foreground"
          >
            {prefix}
          </span>
        </p>
        <p
          id={`${id}-handling`}
          className={
            forwarded ? "sr-only" : `mt-px truncate text-xs ${handlingColor(handling, old)}`
          }
        >
          {describeHandling(route, old)}
        </p>
      </div>
      <span className="flex items-center gap-2 text-xs text-muted-foreground">
        <RouteHealthShape health={health} checker={checker} old={old} />
        <span id={`${id}-health`}>{describeHealth(health, checker, old)}</span>
      </span>
      <span
        className={`flex items-center gap-2 text-xs ${breakerColor(route, old)}`}
      >
        <BreakerIcon state={breaker.state} />
        <span id={`${id}-breaker`} className="whitespace-nowrap">
          {describeBreaker(route, timeLeft(route), old)}
        </span>
      </span>
    </li>
  )
}

function breakerColor({ handling, breaker }: Route, old: boolean) {
  if (old || breaker.state === "closed") {
    return "text-muted-foreground"
  }
  return breaker.state === "half-open" || handling === "ready_to_test"
    ? "font-medium text-unknown"
    : "font-medium text-destructive-text"
}
