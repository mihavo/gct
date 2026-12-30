import { Squares } from "@/components/Squares"
import { matches, type HandlingFilter } from "@/gate/filters"
import { groupRoutes } from "@/gate/groups"
import { HandlingMark } from "@/gate/icons"
import type { Route } from "@/gate/routes"
import { describeHandling, lowerFirst } from "@/gate/words"

type HandlingSquaresProps = {
  routes: Route[]
  selected?: Route
  filter?: HandlingFilter
  old: boolean
  onPick: (name: string) => void
}

export function HandlingSquares({
  routes,
  selected,
  filter,
  old,
  onPick,
}: HandlingSquaresProps) {
  return (
    <Squares
      label="Request handling of each route"
      items={groupRoutes(routes).flatMap((group) => group.routes)}
      selected={selected}
      describe={(route) =>
        `${route.name}, ${lowerFirst(describeHandling(route, old))}`
      }
      look={({ handling }) => look(handling, old)}
      mark={({ handling }) => <HandlingMark handling={handling} />}
      isFaded={(route) => !matches(route, filter)}
      onPick={onPick}
    />
  )
}

function look(handling: Route["handling"], old: boolean) {
  if (old) {
    return "border border-control text-muted-foreground"
  }
  switch (handling) {
    case "turned_away":
      return "bg-destructive text-white"
    case "testing":
    case "ready_to_test":
      return "border border-unknown bg-unknown-soft text-unknown"
    case "forwarded":
      return "bg-square"
  }
}
