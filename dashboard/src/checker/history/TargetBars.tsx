import { memo, type KeyboardEvent, type PointerEvent } from "react"
import { clamp } from "@/checker/history/clamp"
import type { TargetRow } from "@/checker/history/rows"
import { formatUptime } from "@/checker/history/words"
import { DayBars } from "@/checker/history/DayBars"
import { HealthShape } from "@/components/icons"
import { useLostFocus, type LostFocus } from "@/components/RowList"
import type { Health } from "@/targets"

export type Pointing = {
  name: string
  day: number
  strip: HTMLElement
}

type TargetBarsProps = {
  name: string
  health: Health
  old: boolean
  until?: string
  row?: TargetRow
  pointed?: number
  pointedWords?: string
  lostFocus: LostFocus
  onHover: (pointing?: Pointing) => void
  onCursor: (pointing?: Pointing) => void
}

export const TargetBars = memo(function TargetBars({
  name,
  health,
  old,
  until,
  row,
  ...props
}: TargetBarsProps) {
  return (
    <li className="min-w-0 pt-[9px] pb-1">
      <div className="flex h-[22px] items-center gap-[9px]">
        <HealthShape health={health} old={old} />
        <span className="truncate font-medium" title={name}>
          {name}
        </span>
        <span className="sr-only">{old ? `was ${health}` : health}</span>
        {row && (
          <span
            className={`ml-auto font-medium whitespace-nowrap ${until ? "text-muted-foreground" : ""}`}
          >
            {row.uptime !== undefined && (
              <span className="sr-only">Uptime </span>
            )}
            {formatUptime(row.uptime)}
          </span>
        )}
      </div>
      {row ? (
        <Strip name={name} until={until} row={row} {...props} />
      ) : (
        <p className="mt-[5px] h-7 text-xs/7 text-muted-foreground">
          History not loaded yet
        </p>
      )}
    </li>
  )
})

function Strip({
  name,
  until,
  row: { days, summary },
  pointed,
  pointedWords,
  lostFocus,
  onHover,
  onCursor,
}: Omit<TargetBarsProps, "row" | "health" | "old"> & { row: TargetRow }) {
  const last = days.length - 1

  function followPointer(event: PointerEvent<HTMLElement>) {
    const strip = event.currentTarget
    const { left, width } = strip.getBoundingClientRect()
    if (event.pointerType === "touch" || width === 0) {
      return
    }
    const index = Math.floor(((event.clientX - left) / width) * days.length)
    const { start } = days[clamp(index, 0, last)]
    onHover({ name, day: start, strip })
  }

  function followKeys(event: KeyboardEvent<HTMLElement>) {
    if (event.altKey || event.ctrlKey || event.metaKey || event.shiftKey) {
      return
    }
    if (event.key === "Escape") {
      onCursor(undefined)
      return
    }
    const to = {
      ArrowLeft: pointed === undefined ? last : Math.max(pointed - 1, 0),
      ArrowRight: pointed === undefined ? last : Math.min(pointed + 1, last),
      Home: 0,
      End: last,
    }[event.key]
    if (to === undefined) {
      return
    }
    event.preventDefault()
    const strip = event.currentTarget
    strip.scrollIntoView({ block: "nearest" })
    onCursor({ name, day: days[to].start, strip })
  }

  return (
    <div
      ref={useLostFocus<HTMLDivElement>({ lostFocus }, name)}
      role="slider"
      tabIndex={0}
      aria-label={`${name}, history by day`}
      aria-valuemin={1}
      aria-valuemax={days.length}
      aria-valuenow={(pointed ?? last) + 1}
      aria-valuetext={
        pointedWords ?? (until ? `${summary}, until ${until}` : summary)
      }
      onPointerMove={followPointer}
      onPointerLeave={() => onHover(undefined)}
      onBlur={() => onCursor(undefined)}
      onKeyDown={followKeys}
      className="relative mt-[5px] h-7 scroll-mt-16 scroll-mb-4 rounded-[3px] focus-visible:outline-offset-2"
    >
      {pointed !== undefined && (
        <span
          className="absolute -inset-y-1 rounded-[3px] bg-control"
          style={{
            left: `${(pointed / days.length) * 100}%`,
            width: `${100 / days.length}%`,
          }}
        />
      )}
      <DayBars days={days} />
    </div>
  )
}
