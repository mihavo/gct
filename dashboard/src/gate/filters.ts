import type { Route } from "@/gate/routes"

export const handlingFilters = ["turned_away", "testing", "forwarded"] as const

export type HandlingFilter = (typeof handlingFilters)[number]

export function filterRoutes(routes: Route[], filter?: HandlingFilter) {
  return routes.filter((route) => matches(route, filter))
}

export function matches({ handling }: Route, filter?: HandlingFilter) {
  return (
    !filter ||
    filter === (handling === "ready_to_test" ? "testing" : handling)
  )
}
