import type { ReactNode } from "react"
import { ShowIn } from "@/components/ShowIn"
import { Badge } from "@/components/ui/badge"
import { BreakerBox } from "@/gate/BreakerBox"
import { formatLength } from "@/gate/durations"
import { HandlingIcon } from "@/gate/icons"
import { requestPath } from "@/gate/path"
import { RequestPath } from "@/gate/RequestPath"
import type { Answer, Checker, Route } from "@/gate/routes"
import {
  describeHandling,
  describeHealth,
  describeRateLimit,
  describeThreshold,
  upperFirst,
} from "@/gate/words"

const handlingVariants = {
  forwarded: "healthy",
  turned_away: "unhealthy",
  testing: "unknown",
  ready_to_test: "unknown",
} as const

export function RouteDetails({
  route,
  checker,
  rateLimit,
  old,
  timeLeft,
  setUp,
}: {
  route: Route
  checker: Checker
  rateLimit: Answer["rate_limit"]
  old: boolean
  timeLeft: number | undefined
  setUp: string[]
}) {
  const { name, prefix, handling, health, settings } = route
  const hasNoTarget = checker !== "not_used" && health === "no_target"
  return (
    <section
      aria-label="Selected route"
      className={old ? "text-muted-foreground" : ""}
    >
      <div className="px-[22px] pt-4 pb-4">
        <div className="flex flex-wrap items-start gap-x-4 gap-y-2">
          <div className="flex flex-1 basis-40 flex-wrap items-baseline gap-x-2.5">
            <h2 className="text-xl/7 font-semibold tracking-[-0.015em] wrap-anywhere text-foreground">
              {name}
            </h2>
            <p className="wrap-anywhere text-muted-foreground">{prefix}</p>
          </div>
          <div className="flex gap-2">
            <ShowIn
              page="checker"
              name={name}
              setUp={setUp}
              closed={
                hasNoTarget
                  ? upperFirst(describeHealth(health, checker, old))
                  : undefined
              }
            />
            <ShowIn page="tailer" name={name} setUp={setUp} />
          </div>
        </div>
        <div className="mt-2 flex items-center gap-3">
          <Badge
            size="status"
            variant={old ? "old" : handlingVariants[handling]}
            render={<p />}
          >
            <HandlingIcon handling={handling} />
            {describeHandling(route, old)}
          </Badge>
          {handling === "turned_away" && (
            <Badge variant={old ? "old" : "secondary"}>503</Badge>
          )}
        </div>
      </div>
      <Part title="Request path">
        <RequestPath steps={requestPath(route, checker, old)} old={old} />
      </Part>
      <Part title="Breaker">
        <BreakerBox route={route} old={old} timeLeft={timeLeft} />
      </Part>
      <Part title="Rate limit">
        <p className="font-medium">{describeRateLimit(rateLimit)}</p>
      </Part>
      <dl className="flex flex-wrap justify-between gap-x-4 gap-y-2.5 border-y bg-quiet px-[22px] py-3.5">
        <Setting label="Upstream timeout">
          {formatLength(settings.upstream_timeout_ms)}
        </Setting>
        <Setting label="Retries">{settings.retries}</Setting>
        <Setting label="Retry delay">
          {formatLength(settings.retry_delay_ms)}
        </Setting>
        <Setting label="Breaker opens after">
          {describeThreshold(settings.breaker_failure_threshold)}
        </Setting>
        <Setting label="Stays open for">
          {formatLength(settings.breaker_open_ms)}
        </Setting>
      </dl>
    </section>
  )
}

function Part({ title, children }: { title: string; children: ReactNode }) {
  return (
    <div className="border-t px-[22px] pt-3.5 pb-[18px]">
      <h3 className="mb-3 text-xs font-medium text-muted-foreground">
        {title}
      </h3>
      {children}
    </div>
  )
}

function Setting({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div>
      <dt className="text-xs text-muted-foreground">{label}</dt>
      <dd className="mt-0.5 font-medium">{children}</dd>
    </div>
  )
}
