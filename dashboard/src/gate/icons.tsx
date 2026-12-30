import type { ReactNode } from "react"
import { HealthShape } from "@/components/icons"
import type { Breaker, Checker, Route, RouteHealth } from "@/gate/routes"

const handlingShapes: Record<Route["handling"], ReactNode> = {
  forwarded: <path d="M2.5 8h11M9.7 4.2 13.5 8l-3.8 3.8" />,
  turned_away: <path d="M5.8 2.8 2.6 6l3.2 3.2M2.6 6h7.2a3 3 0 0 1 3 3v4" />,
  testing: <path d="M1.5 8h2M6 8h2M10.5 8h4M11.7 5.2 14.5 8l-2.8 2.8" />,
  ready_to_test: (
    <>
      <circle cx="8" cy="8" r="6.2" />
      <path d="M6.6 5.4 10.6 8l-4 2.6z" />
    </>
  ),
}

export function HandlingIcon({ handling }: { handling: Route["handling"] }) {
  return (
    <svg
      viewBox="0 0 16 16"
      className="size-4 shrink-0 fill-none stroke-current stroke-[1.4]"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      {handlingShapes[handling]}
    </svg>
  )
}

const handlingMarks: Record<Route["handling"], ReactNode> = {
  forwarded: null,
  turned_away: <path d="M3 11 11 3" strokeWidth="2.6" />,
  testing: <path d="M7 7h0" strokeWidth="5" />,
  ready_to_test: (
    <path d="M4 2.5 11 7l-7 4.5z" className="fill-current" strokeWidth="1.4" />
  ),
}

export function HandlingMark({ handling }: { handling: Route["handling"] }) {
  return (
    <svg
      viewBox="0 0 14 14"
      className="size-2 fill-none stroke-current"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      {handlingMarks[handling]}
    </svg>
  )
}

export function handlingColor(handling: Route["handling"], old: boolean) {
  if (old || handling === "forwarded") {
    return "text-muted-foreground"
  }
  return handling === "turned_away" ? "text-destructive-text" : "text-unknown"
}

export function CheckIcon() {
  return (
    <svg
      viewBox="0 0 16 16"
      className="size-4 shrink-0 fill-none stroke-current stroke-[1.6]"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      <path d="m4 8.4 2.7 2.7L12 5.4" />
    </svg>
  )
}

export function WarningIcon() {
  return (
    <svg
      viewBox="0 0 16 16"
      className="size-4 shrink-0 fill-none stroke-unknown stroke-[1.4]"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      <path d="M8 2.2 14.4 13.4H1.6zM8 6.5v3.2M8 11.6v.1" />
    </svg>
  )
}

const breakerLevers: Record<Breaker["state"], ReactNode> = {
  closed: <path d="M7.9 8h8.2" />,
  open: <path d="m7.4 6.7 7-5.9" />,
  "half-open": <path d="m7.7 6.9 7.6-3.4" strokeDasharray="2.8 2.8" />,
}

export function BreakerIcon({
  state,
  large = false,
}: {
  state: Breaker["state"]
  large?: boolean
}) {
  return (
    <svg
      viewBox="0 0 24 11"
      className={`shrink-0 fill-none stroke-current ${large ? "h-[22px] w-12 stroke-[1.2]" : "h-[11px] w-6 stroke-[1.4]"}`}
      strokeLinecap="round"
      aria-hidden="true"
    >
      <path d="M.8 8h3.3M19.9 8h3.3" />
      <circle cx="6" cy="8" r="1.9" />
      <circle cx="18" cy="8" r="1.9" />
      {breakerLevers[state]}
    </svg>
  )
}

export function RouteHealthShape({
  health,
  checker,
  old,
}: {
  health: RouteHealth
  checker: Checker
  old: boolean
}) {
  if (checker !== "not_used" && health !== "no_target") {
    return <HealthShape health={health} old={old} />
  }
  return (
    <svg
      viewBox="0 0 14 14"
      className="size-3 shrink-0 fill-none stroke-[1.6]"
      strokeLinecap="round"
      aria-hidden="true"
    >
      {checker === "not_used" ? (
        <path d="M4 7h6" className="stroke-muted-foreground" />
      ) : (
        <circle
          cx="7"
          cy="7"
          r="6"
          strokeDasharray="2 2.71"
          className={old ? "stroke-muted-foreground" : "stroke-unknown"}
        />
      )}
    </svg>
  )
}
