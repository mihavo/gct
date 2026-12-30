import type { ReactNode } from "react"
import type { Health } from "@/targets"

function LineIcon({ children }: { children: ReactNode }) {
  return (
    <svg
      viewBox="0 0 16 16"
      className="size-4 fill-none stroke-current stroke-[1.4]"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      {children}
    </svg>
  )
}

export function CheckerIcon() {
  return (
    <LineIcon>
      <polyline points="1.5,8 4.5,8 6.5,3.5 9.5,12.5 11.5,8 14.5,8" />
    </LineIcon>
  )
}

export function GateIcon() {
  return (
    <LineIcon>
      <rect x="4.5" y="5.5" width="4" height="5" />
      <path d="M1 8h3.5M8.5 8h4M6.5 5.5V3h6M6.5 10.5V13h6" />
      <circle cx="13.6" cy="3" r="1.1" />
      <circle cx="13.6" cy="8" r="1.1" />
      <circle cx="13.6" cy="13" r="1.1" />
    </LineIcon>
  )
}

export function TailerIcon() {
  return (
    <LineIcon>
      <path d="M2 3.5h12M2 6.5h8M2 9.5h11M2 12.5h5" />
    </LineIcon>
  )
}

export function ClockIcon() {
  return (
    <LineIcon>
      <circle cx="8" cy="8" r="6.2" />
      <path d="M8 4.5V8l2.4 1.6" />
    </LineIcon>
  )
}

export function ThemeIcon() {
  return (
    <LineIcon>
      <circle cx="8" cy="8" r="6.2" />
      <path d="M8 1.8a6.2 6.2 0 0 1 0 12.4z" className="fill-current" />
    </LineIcon>
  )
}

const cross = "M4.3 4.3l5.4 5.4M9.7 4.3l-5.4 5.4"
const dash = "M4.4 7h5.2"

const healthShapes: Record<Health, ReactNode> = {
  healthy: <circle cx="7" cy="7" r="5" className="fill-healthy" />,
  unhealthy: (
    <>
      <rect width="14" height="14" rx="2" className="fill-destructive" />
      <path d={cross} className="stroke-white" />
    </>
  ),
  unknown: (
    <>
      <circle cx="7" cy="7" r="6" className="stroke-unknown" />
      <path d={dash} className="stroke-unknown" />
    </>
  ),
}

const oldHealthShapes: Record<Health, ReactNode> = {
  healthy: <circle cx="7" cy="7" r="5" />,
  unhealthy: (
    <>
      <rect x="0.8" y="0.8" width="12.4" height="12.4" rx="1.6" />
      <path d={cross} />
    </>
  ),
  unknown: (
    <>
      <circle cx="7" cy="7" r="6" />
      <path d={dash} />
    </>
  ),
}

export function HealthShape({ health, old }: { health: Health; old: boolean }) {
  return (
    <svg
      viewBox="0 0 14 14"
      className="size-3 shrink-0 fill-none stroke-[1.6]"
      strokeLinecap="round"
      aria-hidden="true"
    >
      {old ? (
        <g className="stroke-muted-foreground">{oldHealthShapes[health]}</g>
      ) : (
        healthShapes[health]
      )}
    </svg>
  )
}

export function HealthMark({ health }: { health: Health }) {
  return (
    <svg
      viewBox="0 0 14 14"
      className="size-2 fill-none stroke-current stroke-[2.6]"
      strokeLinecap="round"
      aria-hidden="true"
    >
      {health !== "healthy" && <path d={health === "unhealthy" ? cross : dash} />}
    </svg>
  )
}
