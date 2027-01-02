import { useLayoutEffect, useRef } from "react"
import { clamp } from "@/checker/history/clamp"
import type { DayWords } from "@/checker/history/words"
import { ResultBadge } from "@/checker/ResultBadge"

const gap = 8
const margin = 4

type DayCardProps = {
  words: DayWords
  strip: HTMLElement
  index: number
  count: number
  old: boolean
}

export function DayCard({ words, strip, index, count, old }: DayCardProps) {
  const card = useRef<HTMLDivElement>(null)

  useLayoutEffect(() => {
    const placeCard = () => place(card.current!, strip, (index + 0.5) / count)
    placeCard()
    window.addEventListener("resize", placeCard)
    return () => window.removeEventListener("resize", placeCard)
  })

  return (
    <div
      ref={card}
      aria-hidden="true"
      data-day-card=""
      className="pointer-events-none absolute z-20 w-80 rounded-[10px] border bg-popover px-3 pt-2.5 pb-2 shadow-lg"
    >
      <p className="flex justify-between gap-2.5 leading-5">
        <strong className="font-semibold">{words.date}</strong>
        <span>{words.state}</span>
      </p>
      {words.outages.length > 0 && (
        <ul className="mt-1 border-t pt-1 text-xs">
          {words.outages.map(({ time, result, length }, index) => (
            <li
              key={index}
              className="grid min-h-[26px] grid-cols-[minmax(0,1fr)_auto_auto] items-center gap-2"
            >
              <span>{time}</span>
              <ResultBadge result={result} old={old} />
              <span className="text-right">{length}</span>
            </li>
          ))}
        </ul>
      )}
      {words.notes.map((note) => (
        <p key={note} className="py-0.5 text-xs text-muted-foreground">
          {note}
        </p>
      ))}
    </div>
  )
}

function place(card: HTMLElement, strip: HTMLElement, share: number) {
  const inner = card.offsetParent
  const list = inner?.parentElement
  if (!inner || !list) {
    return
  }
  const bars = strip.getBoundingClientRect()
  const origin = inner.getBoundingClientRect()
  const view = list.getBoundingClientRect()
  const { offsetWidth: width, offsetHeight: height } = card

  const center = bars.left + bars.width * share
  const left = clamp(
    center - width / 2,
    origin.left + margin,
    origin.right - width - margin
  )
  const below = bars.bottom + gap
  const above = bars.top - gap - height
  const lowest = view.bottom - height - margin
  const beside = below <= lowest || above < view.top ? below : above
  const isInView = bars.bottom > view.top && bars.top < view.bottom
  const top = isInView ? clamp(beside, view.top + margin, lowest) : beside
  card.style.left = `${left - origin.left}px`
  card.style.top = `${top - origin.top}px`
}
