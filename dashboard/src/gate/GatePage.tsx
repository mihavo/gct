import { NothingToShow, PagePanel } from "@/components/PagePanel"
import { Badge } from "@/components/ui/badge"
import { groupRoutes } from "@/gate/groups"
import { afterHiding, pageState, type StateWithRows } from "@/gate/pageState"
import { RouteList } from "@/gate/RouteList"
import { fetchRoutes } from "@/gate/routes"
import { summarize } from "@/gate/words"
import type { PageProps } from "@/pages"
import { formatAge, formatTime, useNow } from "@/times"
import { useAnswers } from "@/useAnswers"
import { useSelection } from "@/useSelection"

export function GatePage({ opened }: PageProps) {
  const state = pageState(useAnswers(fetchRoutes, afterHiding))
  const rows = "received" in state ? state : undefined
  const routes = rows?.received.answer.routes ?? []
  const [selected, select] = useSelection({
    opened,
    parameter: "route",
    received: rows?.received,
    items: routes,
    first: groupRoutes(routes)[0]?.routes[0],
  })

  return (
    <PagePanel
      name="Gate"
      header={
        <>
          {state.name.startsWith("unreachable") && (
            <Badge size="pill" render={<p role="alert" />}>
              Can't reach the gate
            </Badge>
          )}
          {state.name === "loading" && (
            <Badge size="pill" render={<p />}>
              Loading routes
            </Badge>
          )}
          {rows && <Summary {...rows} />}
          {state.name !== "loading" && <LatestAnswer rows={rows} />}
        </>
      }
    >
      {state.name === "unreachable" && (
        <NothingToShow>No routes to show</NothingToShow>
      )}
      {rows && (
        <RouteList
          routes={routes}
          stateName={rows.name}
          selected={selected}
          onSelect={select}
          checker={rows.received.answer.checker}
          old={rows.old}
        />
      )}
    </PagePanel>
  )
}

function Summary({ received, old }: StateWithRows) {
  const { routes } = received.answer
  const urgent =
    !old && routes.some(({ handling }) => handling === "turned_away")
  return (
    <Badge
      size="pill"
      variant={urgent ? "destructive" : "secondary"}
      render={<p />}
    >
      {summarize(routes, old)}
    </Badge>
  )
}

function LatestAnswer({ rows }: { rows?: StateWithRows }) {
  const now = useNow(rows?.name === "current")
  return (
    <p className="ml-auto text-muted-foreground">
      {!rows ? (
        "No answer received"
      ) : rows.old ? (
        `Last answer at ${formatTime(Date.parse(rows.received.answer.now))}`
      ) : (
        <>
          Updated{" "}
          <span className="inline-block min-w-10">
            {describeAge(now - rows.received.at)}
          </span>
        </>
      )}
    </p>
  )
}

function describeAge(milliseconds: number) {
  return milliseconds < 1000 ? "now" : formatAge(milliseconds)
}
