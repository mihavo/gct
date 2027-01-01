import { useState } from "react"
import { BannerStrip } from "@/components/BannerStrip"
import { NothingToShow, PagePanel } from "@/components/PagePanel"
import { Badge } from "@/components/ui/badge"
import type { HandlingFilter } from "@/gate/filters"
import { groupRoutes } from "@/gate/groups"
import { WarningIcon } from "@/gate/icons"
import {
  afterHiding,
  pageState,
  type PageState,
  type StateWithRows,
} from "@/gate/pageState"
import { RouteDetails } from "@/gate/RouteDetails"
import { RouteList } from "@/gate/RouteList"
import { fetchRoutes, type Route } from "@/gate/routes"
import { timeLeft } from "@/gate/timeLeft"
import { summarize } from "@/gate/words"
import type { PageProps } from "@/pages"
import { formatAge, formatDateAndTime, formatTime, useNow } from "@/times"
import { useAnswers } from "@/useAnswers"
import { useSelection } from "@/useSelection"

export function GatePage({ opened, setUp }: PageProps) {
  const state = pageState(useAnswers(fetchRoutes, afterHiding))
  const [filter, setFilter] = useState<HandlingFilter>()
  const now = useNow(state.name === "current")
  const rows = "old" in state ? state : undefined
  const routes = rows?.received.answer.routes ?? []
  const [selected, select] = useSelection({
    opened,
    parameter: "route",
    received: rows?.received,
    items: routes,
    first: groupRoutes(routes)[0]?.routes[0],
  })

  function timeLeftNow(route: Route) {
    return rows && !rows.old ? timeLeft(route, rows.received, now) : undefined
  }

  return (
    <PagePanel
      name="Gate"
      header={
        <>
          {state.name === "unreachable" && (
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
          {state.name !== "loading" && <LatestAnswer state={state} now={now} />}
        </>
      }
    >
      <Banner state={state} />
      <CheckerStrip state={state} />
      {state.name === "unreachable" && (
        <NothingToShow>No routes to show</NothingToShow>
      )}
      {rows && (
        <RouteList
          routes={routes}
          stateName={rows.name}
          filter={filter}
          onFilter={setFilter}
          selected={selected}
          onSelect={select}
          checker={rows.received.answer.checker}
          old={rows.old}
          timeLeft={timeLeftNow}
        >
          <div className="w-2/5 min-w-[460px] shrink-0 overflow-y-auto border-l">
            {selected && (
              <RouteDetails
                route={selected}
                checker={rows.received.answer.checker}
                rateLimit={rows.received.answer.rate_limit}
                old={rows.old}
                timeLeft={timeLeftNow(selected)}
                setUp={setUp}
              />
            )}
          </div>
        </RouteList>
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

function LatestAnswer({
  state,
  now,
}: {
  state: Exclude<PageState, { name: "loading" }>
  now: number
}) {
  return (
    <p className="ml-auto text-muted-foreground">
      {!state.received ? (
        "No answer received"
      ) : state.name !== "current" ? (
        `Last answer at ${formatTime(Date.parse(state.received.answer.now))}`
      ) : (
        <>
          Updated{" "}
          <span className="inline-block min-w-10">
            {describeAge(now - state.received.at)}
          </span>
        </>
      )}
    </p>
  )
}

function Banner({ state }: { state: PageState }) {
  if (state.name !== "unreachable with rows") {
    return null
  }
  const lastAnswer = Date.parse(state.received.answer.now)
  return (
    <BannerStrip>
      <strong className="font-semibold">Can't reach the gate</strong>
      <span> Last answer from {formatDateAndTime(lastAnswer)}</span>
    </BannerStrip>
  )
}

function CheckerStrip({ state }: { state: PageState }) {
  const lost =
    state.name === "current" && state.received.answer.checker === "lost"
  return (
    <div role="status" className="shrink-0">
      {lost && (
        <p className="flex h-9 items-center gap-2.5 bg-unknown-soft px-4">
          <WarningIcon />
          <strong className="font-semibold">
            No recent health from the checker.
          </strong>
          <span> Requests are forwarded</span>
        </p>
      )}
    </div>
  )
}

function describeAge(milliseconds: number) {
  return milliseconds < 1000 ? "now" : formatAge(milliseconds)
}
