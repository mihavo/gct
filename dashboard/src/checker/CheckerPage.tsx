import type { ReactNode } from "react"
import type { PageState, StateWithRows } from "@/checker/pageState"
import { summarize } from "@/checker/summary"
import { TargetDetails } from "@/checker/TargetDetails"
import { TargetList } from "@/checker/TargetList"
import {
  formatAge,
  formatDateAndTime,
  formatTime,
  useNow,
} from "@/checker/times"
import { useSelectedTarget } from "@/checker/useSelectedTarget"
import { useTargets } from "@/checker/useTargets"
import { ClockIcon } from "@/components/icons"
import { Badge } from "@/components/ui/badge"

export function CheckerPage() {
  const state = useTargets()
  const now = useNow(state.name === "current")
  const rows = "received" in state ? state : undefined
  const targets = rows?.received.answer.targets ?? []
  const [selected, select] = useSelectedTarget(targets)

  function when(time: number) {
    if (!rows || rows.old) {
      return formatTime(time)
    }
    const { answer, at } = rows.received
    return formatAge(Date.parse(answer.now) - time + Math.max(0, now - at))
  }

  return (
    <main className="my-2 mr-2 flex min-w-0 flex-1 flex-col overflow-hidden rounded-xl border bg-card shadow-xs dark:shadow-none">
      <header className="flex h-12 shrink-0 items-center gap-2.5 border-b pr-2.5 pl-4">
        <h1 className="text-[0.875rem]/[1.125rem] font-semibold">Checker</h1>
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
      </header>
      <Banner state={state} />
      {state.name === "unreachable" && (
        <p className="flex flex-1 items-center justify-center bg-quiet text-base font-semibold">
          No results to show
        </p>
      )}
      {rows && (
        <div className="flex min-h-0 flex-1">
          <TargetList
            targets={targets}
            stateName={rows.name}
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
              />
            )}
          </div>
        </div>
      )}
    </main>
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

function Banner({ state }: { state: PageState }) {
  switch (state.name) {
    case "stale":
      return (
        <BannerStrip>
          <strong className="font-semibold">
            No new results since {formatDateAndTime(state.latest)}
          </strong>
        </BannerStrip>
      )
    case "unreachable with rows":
      return (
        <BannerStrip>
          <strong className="font-semibold">Can't reach the checker</strong>
          {state.latest !== undefined && (
            <span> Last results from {formatDateAndTime(state.latest)}</span>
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

function BannerStrip({ children }: { children: ReactNode }) {
  return (
    <div
      role="alert"
      className="flex h-9 shrink-0 items-center gap-2.5 bg-foreground px-4 text-card"
    >
      <ClockIcon />
      {children}
    </div>
  )
}
