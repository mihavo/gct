import { useMemo, useState } from "react"
import { groupTargets } from "@/checker/groups"
import type { Range } from "@/checker/history/days"
import * as history from "@/checker/history/historyState"
import { HistoryView } from "@/checker/history/HistoryView"
import {
  afterHiding,
  pageState,
  type PageState,
  type StateWithRows,
} from "@/checker/pageState"
import { summarize } from "@/checker/summary"
import { TargetDetails } from "@/checker/TargetDetails"
import { noFilter } from "@/checker/targetFilter"
import { TargetList } from "@/checker/TargetList"
import { BannerStrip } from "@/components/BannerStrip"
import { NothingToShow, PagePanel } from "@/components/PagePanel"
import { Segment, Segments } from "@/components/Segments"
import { Badge } from "@/components/ui/badge"
import { fetchHistory } from "@/history"
import type { PageProps } from "@/pages"
import { fetchTargets } from "@/targets"
import {
  formatAge,
  formatDateAndTime,
  formatTime,
  formatUtcDateAndTime,
  formatUtcTime,
  useNow,
} from "@/times"
import { useAnswers } from "@/useAnswers"
import { goTo } from "@/usePlace"
import { useSelection } from "@/useSelection"

const views = {
  list: { name: "List", address: "/checker" },
  history: { name: "History", address: "/checker?view=history" },
}

type View = keyof typeof views

const localTimes = { time: formatTime, dateAndTime: formatDateAndTime }
const utcTimes = { time: formatUtcTime, dateAndTime: formatUtcDateAndTime }

export function CheckerPage({ opened, setUp }: PageProps) {
  const view: View = opened.get("view") === "history" ? "history" : "list"
  const times = view === "history" ? utcTimes : localTimes
  const known = useAnswers(fetchTargets, afterHiding)
  const state = pageState(known)
  const [filter, setFilter] = useState(noFilter)
  const [range, setRange] = useState<Range>(90)
  const now = useNow(state.name === "current")
  const rows = "received" in state ? state : undefined
  const targets = rows?.received.answer.targets ?? []
  const knownHistory = useAnswers(fetchHistory, history.afterHiding, {
    intervalMs: 60_000,
    open: view === "history",
    askOnChangeOf: history.healthsOf(rows?.received.answer.targets),
    askOnReturn: known.returns,
  })
  const historyState = useMemo(
    () => history.historyState(knownHistory),
    [knownHistory]
  )
  const [selected, select] = useSelection({
    opened,
    parameter: "target",
    received: rows?.received,
    items: targets,
    first: groupTargets(targets)[0]?.targets[0],
  })

  function when(time: number) {
    if (!rows || rows.old) {
      return times.time(time)
    }
    const { answer, at } = rows.received
    return formatAge(Date.parse(answer.now) - time + Math.max(0, now - at))
  }

  return (
    <PagePanel
      name="Checker"
      header={
        <>
          {state.name === "unreachable" && (
            <Badge size="pill" render={<p role="alert" />}>
              Can't reach the checker
            </Badge>
          )}
          {state.name === "loading" && (
            <Badge size="pill" render={<p />}>
              Loading targets
            </Badge>
          )}
          {rows && <Summary {...rows} />}
          {state.name !== "loading" && (
            <LatestResult old={rows?.old} latest={rows?.latest} when={when} />
          )}
          <ViewSwitch
            view={view}
            className={state.name === "loading" ? "ml-auto" : ""}
          />
        </>
      }
    >
      <Banner state={state} dateAndTime={times.dateAndTime} />
      {state.name === "unreachable" && (
        <NothingToShow>No results to show</NothingToShow>
      )}
      {rows && view === "history" && (
        <HistoryView
          targets={targets}
          stateName={rows.name}
          old={rows.old}
          state={historyState}
          filter={filter}
          onFilter={setFilter}
          range={range}
          onRange={setRange}
        />
      )}
      {rows && view === "list" && (
        <div className="flex min-h-0 flex-1">
          <TargetList
            targets={targets}
            stateName={rows.name}
            filter={filter}
            onFilter={setFilter}
            selected={selected}
            onSelect={select}
            old={rows.old}
            when={when}
          />
          <div className="w-[400px] shrink-0 overflow-y-auto min-[1800px]:w-[480px]">
            {selected && (
              <TargetDetails
                target={selected}
                threshold={rows.received.answer.failure_threshold}
                old={rows.old}
                when={when}
                setUp={setUp}
              />
            )}
          </div>
        </div>
      )}
    </PagePanel>
  )
}

function ViewSwitch({ view, className }: { view: View; className: string }) {
  return (
    <Segments label="View" className={className}>
      {(Object.keys(views) as View[]).map((id) => (
        <Segment
          key={id}
          active={id === view}
          onClick={() => id !== view && goTo(views[id].address)}
        >
          {views[id].name}
        </Segment>
      ))}
    </Segments>
  )
}

function Summary({ received, old }: StateWithRows) {
  const { targets } = received.answer
  const urgent =
    !old && targets.some((target) => target.health === "unhealthy")
  return (
    <Badge
      size="pill"
      variant={urgent ? "destructive" : "secondary"}
      render={<p />}
    >
      {summarize(targets, old)}
    </Badge>
  )
}

function LatestResult({
  old,
  latest,
  when,
}: {
  old?: boolean
  latest?: number
  when: (time: number) => string
}) {
  return (
    <p className="ml-auto text-muted-foreground">
      {latest === undefined ? (
        "No results received"
      ) : (
        <>
          Latest result {old && "at "}
          <span className={old ? undefined : "inline-block min-w-14"}>
            {when(latest)}
          </span>
        </>
      )}
    </p>
  )
}

function Banner({
  state,
  dateAndTime,
}: {
  state: PageState
  dateAndTime: (time: number) => string
}) {
  switch (state.name) {
    case "stale":
      return (
        <BannerStrip>
          <strong className="font-semibold">
            No new results since {dateAndTime(state.latest)}
          </strong>
        </BannerStrip>
      )
    case "unreachable with rows":
      return (
        <BannerStrip>
          <strong className="font-semibold">Can't reach the checker</strong>
          {state.latest !== undefined && (
            <span> Last results from {dateAndTime(state.latest)}</span>
          )}
        </BannerStrip>
      )
    case "no results arriving":
      return (
        <BannerStrip>
          <strong className="font-semibold">No results are arriving</strong>
        </BannerStrip>
      )
    default:
      return null
  }
}
