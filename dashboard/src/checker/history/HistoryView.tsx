import {
  memo,
  useCallback,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type Dispatch,
  type RefObject,
  type SetStateAction,
} from "react"
import { clamp } from "@/checker/history/clamp"
import { DayCard } from "@/checker/history/DayCard"
import { Legend } from "@/checker/history/DayBars"
import { ranges, type Range } from "@/checker/history/days"
import { hasModifier } from "@/checker/history/hasModifier"
import type { HistoryState } from "@/checker/history/historyState"
import { inOrder, rowsOf } from "@/checker/history/rows"
import {
  TargetBars,
  type Pointing,
  type Position,
} from "@/checker/history/TargetBars"
import { describeDay, sayDay } from "@/checker/history/words"
import { HealthFilters } from "@/checker/HealthFilters"
import type { StateWithRows } from "@/checker/pageState"
import {
  createFilter,
  noFilter,
  type TargetFilter,
} from "@/checker/targetFilter"
import { WhyNoMatch } from "@/checker/WhyNoMatch"
import { BannerStrip } from "@/components/BannerStrip"
import { NoMatch, Toolbar } from "@/components/Filters"
import type { LostFocus } from "@/components/RowList"
import { SearchField } from "@/components/SearchField"
import { Segment, Segments } from "@/components/Segments"
import type { History } from "@/history"
import type { Health, Target } from "@/targets"
import { formatUtcDateAndTime } from "@/times"

type HistoryViewProps = {
  targets: Target[]
  stateName: StateWithRows["name"]
  old: boolean
  state: HistoryState
  filter: TargetFilter
  onFilter: Dispatch<SetStateAction<TargetFilter>>
  range: Range
  onRange: (range: Range) => void
}

const withOwnBanner: StateWithRows["name"][] = [
  "stale",
  "unreachable with rows",
  "no results arriving",
]

export const HistoryView = memo(function HistoryView({
  targets,
  stateName,
  old,
  state,
  filter,
  onFilter,
  range,
  onRange,
}: HistoryViewProps) {
  const list = useRef<HTMLElement>(null)

  const changeFilter = useCallback(
    (changes: Partial<TargetFilter>) => {
      list.current?.scrollTo?.({ top: 0 })
      onFilter((filter) => ({ ...filter, ...changes }))
    },
    [onFilter]
  )

  const search = useCallback(
    (text: string) => changeFilter({ text }),
    [changeFilter]
  )

  function changeHealth(health?: Health) {
    if (health !== filter.health) {
      changeFilter({ health })
    }
  }

  return (
    <>
      {state.name === "shown" &&
        state.failed &&
        !withOwnBanner.includes(stateName) && (
          <BannerStrip>
            <strong className="font-semibold">Can't read the history</strong>
            <span>
              Last history from{" "}
              {formatUtcDateAndTime(Date.parse(state.history.now))}
            </span>
          </BannerStrip>
        )}
      <Toolbar>
        <HealthFilters
          targets={targets}
          filter={filter.health}
          old={old}
          onFilter={changeHealth}
        />
        <SearchField
          label="Search targets"
          text={filter.text}
          onChange={search}
          className="min-w-[140px] flex-1"
        />
        <Segments label="Period">
          {ranges.map((days) => (
            <Segment
              key={days}
              label={`${days} days`}
              active={days === range}
              onClick={() => onRange(days)}
            >
              {days}d
            </Segment>
          ))}
        </Segments>
      </Toolbar>
      {state.name === "shown" ? (
        <Overview
          list={list}
          targets={targets}
          history={state.history}
          old={old}
          historyOld={old || state.old}
          filter={filter}
          range={range}
          onShowAll={() => changeFilter(noFilter)}
        />
      ) : (
        <NoHistory
          name={state.name}
          unreachable={stateName === "unreachable with rows"}
        />
      )}
    </>
  )
})

type OverviewProps = {
  list: RefObject<HTMLElement | null>
  targets: Target[]
  history: History
  old: boolean
  historyOld: boolean
  filter: TargetFilter
  range: Range
  onShowAll: () => void
}

function Overview({
  list,
  targets,
  history,
  old,
  historyOld,
  filter,
  range,
  onShowAll,
}: OverviewProps) {
  const rows = useMemo(() => rowsOf(history, range), [history, range])
  const now = Date.parse(history.now)
  const until = historyOld ? formatUtcDateAndTime(now) : undefined
  const [hovered, setHovered] = useState<Pointing>()
  const [cursor, setCursor] = useState<Pointing>()
  const lostFocus: LostFocus = useRef(undefined)
  const shownBefore = useRef<string[]>([])

  const mouse = useRef<Position>(undefined)
  const mouseAtKey = useRef<Position>(undefined)

  const hover = useCallback((next?: Pointing, position?: Position) => {
    if (position) {
      const { x, y } = position
      const still = mouseAtKey.current
      mouse.current = position
      if (still && still.x === x && still.y === y) {
        return
      }
      mouseAtKey.current = undefined
    }
    setHovered((before) => (isSame(before, next) ? before : next))
  }, [])

  const moveCursor = useCallback((next?: Pointing) => {
    mouseAtKey.current = mouse.current
    setHovered(undefined)
    setCursor(next)
  }, [])

  const leaveCursor = useCallback(() => setCursor(undefined), [])

  useEffect(
    () => () => {
      setHovered(undefined)
      setCursor(undefined)
    },
    []
  )

  const atCursor = find(cursor)
  const pointed = find(hovered) ?? atCursor
  const shown = useSteadyOrder({
    wanted: inOrder(targets.filter(createFilter(filter)), rows),
    targets,
    filter,
    range,
    isHeld: pointed !== undefined,
  })
  const card = pointed && shown.includes(pointed.target) ? pointed : undefined
  const isOpen = card !== undefined

  useEffect(() => {
    if (!isOpen) {
      return
    }
    function closeOnEscape(event: KeyboardEvent) {
      if (event.key === "Escape" && !hasModifier(event)) {
        moveCursor(undefined)
      }
    }
    window.addEventListener("keydown", closeOnEscape, true)
    return () => window.removeEventListener("keydown", closeOnEscape, true)
  }, [isOpen, moveCursor])

  useLayoutEffect(() => {
    if (hovered && !hovered.strip.isConnected) {
      setHovered(undefined)
    }
    if (cursor && !cursor.strip.isConnected) {
      setCursor(undefined)
    }
  })

  useLayoutEffect(() => {
    const before = shownBefore.current
    shownBefore.current = shown.map(({ name }) => name)
    if (!lostFocus.current) {
      return
    }
    const place = before.indexOf(lostFocus.current.row ?? "")
    lostFocus.current = undefined
    if (document.activeElement === document.body) {
      const next = list.current!.querySelectorAll<HTMLElement>(
        "[role='slider'], button"
      )
      next[clamp(place, 0, next.length - 1)]?.focus()
    }
  })

  function find(pointing?: Pointing) {
    const target = targets.find(({ name }) => name === pointing?.name)
    const row = pointing && rows.get(pointing.name)
    const index = row?.days.findIndex(({ start }) => start === pointing?.day)
    if (!pointing || !target || !row || index === undefined || index === -1) {
      return undefined
    }
    const day = row.days[index]
    const words = describeDay(day, row.history, now, historyOld)
    return { target, index, words, said: sayDay(day, words), ...pointing }
  }

  return (
    <>
      <section
        ref={list}
        aria-label="History"
        className="min-h-0 flex-1 overflow-y-auto [scrollbar-color:var(--border)_transparent] [scrollbar-width:thin]"
      >
        <div className="relative min-h-full px-5 pb-4">
          {shown.length > 0 && (
            <Axis
              count={shown.length}
              range={range}
              end={until ? `Until ${until}` : "Today"}
            />
          )}
          <ul
            role="list"
            aria-label="Targets"
            className="grid grid-cols-2 gap-x-9 min-[1800px]:grid-cols-3"
          >
            {shown.map(({ name, health }) => {
              const isPointed = card?.name === name
              return (
                <TargetBars
                  key={name}
                  name={name}
                  health={health}
                  old={old}
                  until={until}
                  row={rows.get(name)}
                  pointed={isPointed ? card.index : undefined}
                  pointedWords={isPointed ? card.said : undefined}
                  cursor={
                    atCursor?.name === name ? atCursor.index : undefined
                  }
                  lostFocus={lostFocus}
                  onHover={hover}
                  onCursor={moveCursor}
                  onLeave={leaveCursor}
                />
              )
            })}
          </ul>
          {targets.length > 0 && shown.length === 0 && (
            <NoMatch
              text={<WhyNoMatch {...filter} old={old} />}
              showAll="Show all targets"
              rows={{ lostFocus }}
              onShowAll={onShowAll}
            />
          )}
          {card && (
            <DayCard
              words={card.words}
              strip={card.strip}
              index={card.index}
              count={range}
              old={historyOld}
            />
          )}
        </div>
      </section>
      <Legend>Days and times are in UTC</Legend>
    </>
  )
}

function Axis({
  count,
  range,
  end,
}: {
  count: number
  range: Range
  end: string
}) {
  return (
    <div className="sticky top-0 z-10 -mx-5 grid grid-cols-2 gap-x-9 border-b bg-card px-5 text-xs/8 text-muted-foreground min-[1800px]:grid-cols-3">
      {["", "", "max-[1799px]:hidden"].slice(0, count).map((look, column) => (
        <p
          key={column}
          aria-hidden={column > 0 || undefined}
          className={`flex justify-between ${look}`}
        >
          <span>{range} days ago</span> <span>{end}</span>
        </p>
      ))}
    </div>
  )
}

const reasons = {
  loading: ["Loading the history"],
  "not available": [
    "The history isn't available",
    "The checker can't use its history file right now",
  ],
  failed: ["Can't read the history", "The page tries again every minute"],
  unreachable: ["No history to show"],
}

function NoHistory({
  name,
  unreachable,
}: {
  name: "loading" | "not available" | "failed"
  unreachable: boolean
}) {
  const [title, detail] =
    reasons[unreachable && name === "failed" ? "unreachable" : name]
  return (
    <div
      role="status"
      className="flex flex-1 flex-col items-center justify-center gap-1 bg-quiet"
    >
      <p className="text-base font-semibold">{title}</p>
      {detail && <p className="text-muted-foreground">{detail}</p>}
    </div>
  )
}

function useSteadyOrder({
  wanted,
  targets,
  filter,
  range,
  isHeld,
}: {
  wanted: Target[]
  targets: Target[]
  filter: TargetFilter
  range: Range
  isHeld: boolean
}) {
  const [held, setHeld] = useState({ names: [] as string[], filter, range })
  const isSteady = isHeld && held.filter === filter && held.range === range
  const shown = isSteady ? keepOrder(held.names, wanted, targets) : wanted
  const names = shown.map(({ name }) => name)
  if (
    held.filter !== filter ||
    held.range !== range ||
    JSON.stringify(names) !== JSON.stringify(held.names)
  ) {
    setHeld({ names, filter, range })
  }
  return shown
}

function keepOrder(names: string[], wanted: Target[], targets: Target[]) {
  const byName = new Map(targets.map((target) => [target.name, target]))
  return [
    ...names.flatMap((name) => byName.get(name) ?? []),
    ...wanted.filter(({ name }) => !names.includes(name)),
  ]
}

function isSame(a?: Pointing, b?: Pointing) {
  return a?.name === b?.name && a?.day === b?.day && a?.strip === b?.strip
}
