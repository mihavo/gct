import type { ReactNode } from "react"
import type { Day, DayState } from "@/checker/history/days"

const slot = 10
const height = 28

type Shape = { look: string; top: number; height: number }

const green = (bottom: number) => ({
  look: "fill-square",
  top: 5,
  height: bottom - 5,
})

const red = (size: number) => ({
  look: "fill-destructive",
  top: height - size,
  height: size,
})

const shapes: Record<DayState, Shape[]> = {
  healthy: [green(height)],
  "under 30m": [green(17), red(9)],
  "under 2h": [green(8), red(18)],
  "2h or more": [red(height)],
  "not running": [{ look: "fill-control", top: 24, height: 4 }],
  "no data": [{ look: "fill-control/60", top: 26, height: 2 }],
}

export function DayBars({ days }: { days: Day[] }) {
  const width = days.length > 30 ? 7 : 8.4
  const paths = new Map<string, string>()
  days.forEach(({ state }, index) => {
    const left = (index * slot + (slot - width) / 2).toFixed(1)
    for (const { look, top, height } of shapes[state]) {
      const bar = `M${left} ${top}h${width}v${height}h-${width}z`
      paths.set(look, (paths.get(look) ?? "") + bar)
    }
  })
  return (
    <svg
      viewBox={`0 0 ${days.length * slot} ${height}`}
      preserveAspectRatio="none"
      className="relative block size-full"
      aria-hidden="true"
    >
      {Array.from(paths, ([look, path]) => (
        <path key={look} d={path} className={look} />
      ))}
    </svg>
  )
}

const legend: [DayState, string][] = [
  ["healthy", "healthy"],
  ["under 30m", "unhealthy under 30m"],
  ["under 2h", "under 2h"],
  ["2h or more", "2h or more"],
  ["not running", "checker not running"],
  ["no data", "no data"],
]

export function Legend({ children }: { children: ReactNode }) {
  return (
    <div className="flex shrink-0 flex-wrap items-center gap-x-4 gap-y-1 border-t px-5 pt-2.5 pb-3 text-xs text-muted-foreground">
      {legend.map(([state, words]) => (
        <span key={state} className="flex items-center gap-1.5">
          <svg
            viewBox={`0 0 18 ${height}`}
            className="h-3.5 w-[9px]"
            aria-hidden="true"
          >
            {shapes[state].map(({ look, top, height }) => (
              <rect
                key={look}
                width="18"
                y={top}
                height={height}
                className={look}
              />
            ))}
          </svg>
          {words}
        </span>
      ))}
      <span className="ml-auto">{children}</span>
    </div>
  )
}
