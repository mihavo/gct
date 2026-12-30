import { BreakerIcon } from "@/gate/icons"
import type { Route } from "@/gate/routes"
import {
  describeBreakerState,
  describeFailures,
  describeHandling,
  describeOpening,
  describeTimeLeft,
  upperFirst,
} from "@/gate/words"

const mostSegments = 8

type BreakerBoxProps = {
  route: Route
  old: boolean
  timeLeft: number | undefined
}

export function BreakerBox({ route, old, timeLeft }: BreakerBoxProps) {
  const inUse = route.reason !== "unhealthy"
  return (
    <div
      className={`flex min-h-20 items-center gap-4 rounded-[10px] border px-4 py-3 ${boxLook(route, inUse, old)}`}
    >
      <BreakerIcon state={route.breaker.state} large />
      <p className="min-w-0 flex-1 text-base font-semibold">
        {upperFirst(describeBreakerState(route, old))}
        {!inUse && ", not in use"}
      </p>
      <div className="w-[150px] shrink-0">
        <BreakerValue
          route={route}
          old={old}
          timeLeft={timeLeft}
          fill={old || !inUse ? "bg-control" : "bg-destructive"}
        />
      </div>
    </div>
  )
}

function BreakerValue({
  route,
  old,
  timeLeft,
  fill,
}: BreakerBoxProps & { fill: string }) {
  const { handling, breaker, settings } = route
  if (handling === "testing" || handling === "ready_to_test") {
    return (
      <>
        <Value>{describeHandling(route, old)}</Value>
        {handling === "testing" && <Note>One client request</Note>}
        {old && breaker.state === "open" && (
          <Note>{upperFirst(describeOpening(breaker.opened_at))}</Note>
        )}
      </>
    )
  }
  if (breaker.state === "closed") {
    const { failed_in_a_row } = breaker
    const threshold = settings.breaker_failure_threshold
    return (
      <>
        <Value>{describeFailures(failed_in_a_row, settings)}</Value>
        <Note>failures in a row</Note>
        <Bar
          share={failed_in_a_row / threshold}
          segments={threshold <= mostSegments ? threshold : 1}
          fill={fill}
        />
      </>
    )
  }
  if (breaker.state === "open" && old) {
    return <Note>{upperFirst(describeOpening(breaker.opened_at))}</Note>
  }
  return (
    timeLeft !== undefined && (
      <>
        <Value>{describeTimeLeft(timeLeft)}</Value>
        <Bar
          share={timeLeft / settings.breaker_open_ms}
          segments={1}
          fill={fill}
        />
      </>
    )
  )
}

function Value({ children }: { children: string }) {
  return (
    <p className="text-base/[1.375rem] font-semibold whitespace-nowrap">
      {children}
    </p>
  )
}

function Note({ children }: { children: string }) {
  return <p className="text-xs">{children}</p>
}

function Bar({
  share,
  segments,
  fill,
}: {
  share: number
  segments: number
  fill: string
}) {
  return (
    <div aria-hidden="true" className="mt-1.5 flex h-1.5 gap-1">
      {Array.from({ length: segments }, (_, index) => (
        <span
          key={index}
          className="flex-1 overflow-hidden rounded-full inset-ring inset-ring-control"
        >
          <span
            className={`block h-full ${fill}`}
            style={{ width: `${within01(share * segments - index) * 100}%` }}
          />
        </span>
      ))}
    </div>
  )
}

function within01(share: number) {
  return Math.min(1, Math.max(0, share))
}

function boxLook(
  { handling, breaker }: Route,
  inUse: boolean,
  old: boolean
) {
  if (!inUse) {
    return "border-dashed border-control text-muted-foreground"
  }
  if (old) {
    return "border-control text-muted-foreground"
  }
  if (handling === "testing" || handling === "ready_to_test") {
    return "border-transparent bg-unknown-soft text-unknown"
  }
  return breaker.state === "open"
    ? "border-transparent bg-destructive-soft text-destructive-text"
    : "bg-quiet"
}
