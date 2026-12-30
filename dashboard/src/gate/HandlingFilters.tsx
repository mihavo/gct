import { Filters } from "@/components/Filters"
import {
  filterRoutes,
  handlingFilters,
  type HandlingFilter,
} from "@/gate/filters"
import { handlingColor, HandlingIcon } from "@/gate/icons"
import type { Route } from "@/gate/routes"
import { filterWords } from "@/gate/words"

type HandlingFiltersProps = {
  routes: Route[]
  filter?: HandlingFilter
  old: boolean
  onFilter: (filter?: HandlingFilter) => void
}

export function HandlingFilters({ routes, ...props }: HandlingFiltersProps) {
  return (
    <Filters
      label="Filter by request handling"
      options={handlingFilters.map((handling) => ({
        value: handling,
        word: filterWords[handling],
        count: filterRoutes(routes, handling).length,
        icon: (
          <span className={handlingColor(handling, props.old)}>
            <HandlingIcon handling={handling} />
          </span>
        ),
      }))}
      total={routes.length}
      {...props}
    />
  )
}
