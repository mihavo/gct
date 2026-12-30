import {
  useCallback,
  useDeferredValue,
  useLayoutEffect,
  useMemo,
  useRef,
  type RefObject,
} from "react"
import { NothingToShow, PagePanel } from "@/components/PagePanel"
import { Badge } from "@/components/ui/badge"
import type { PageProps } from "@/pages"
import { Age } from "@/tailer/Age"
import { FilterPane, formatLines } from "@/tailer/FilterPane"
import {
  countLines,
  countWaiting,
  createFilter,
  hidesSomething,
  noFilters,
  useFilters,
  type Filters,
} from "@/tailer/filters"
import { LostIcon } from "@/tailer/icons"
import { LineList } from "@/tailer/LineList"
import { joinWaiting, type Known } from "@/tailer/pageState"
import { formatDateAndTime, formatTime } from "@/tailer/times"
import { useLines } from "@/tailer/useLines"

export function TailerPage({ opened }: PageProps) {
  const list = useRef<LineList>(null)
  const notePosition = useCallback(() => list.current?.notePosition(), [])
  const [known, follow, updateSources] = useLines(notePosition)
  const [filters, change] = useFilters(opened)
  const { contact, run, lastReadAt: last } = known
  return (
    <PagePanel
      name="Tailer"
      header={
        <>
          <Badge
            size="pill"
            render={
              <p
                role={
                  contact === "lost" && last === undefined ? "alert" : undefined
                }
              />
            }
          >
            {summarize(known)}
          </Badge>
          <LastLine known={known} last={last} />
        </>
      }
    >
      {contact === "lost" && last !== undefined && <LostBanner last={last} />}
      {run === undefined ? (
        <NoLines contact={contact} />
      ) : (
        <FilteredLines
          known={known}
          filters={filters}
          list={list}
          onChange={(changes) => {
            change(changes)
            updateSources()
          }}
          onFollow={follow}
        />
      )}
    </PagePanel>
  )
}

function FilteredLines({
  known,
  filters,
  list,
  onChange,
  onFollow,
}: {
  known: Known
  filters: Filters
  list: RefObject<LineList | null>
  onChange: (changes: Partial<Filters>) => void
  onFollow: (isFollowing: boolean) => void
}) {
  const { contact, sources, rows, rowSources, waiting, lastReadAt } = known
  const input = useRef<HTMLInputElement>(null)
  const applied = useDeferredValue(filters)
  const filter = useMemo(
    () => createFilter(applied, rowSources),
    [applied, rowSources]
  )
  const nextFilter = useMemo(
    () => createFilter(applied, sources),
    [applied, sources]
  )
  const shownRows = useMemo(() => filter(rows), [filter, rows])
  const shown = useMemo(() => countLines(shownRows), [shownRows])
  const total = useMemo(() => countLines(rows), [rows])
  const newLines = useMemo(
    () =>
      waiting.length > 0
        ? countWaiting(nextFilter(joinWaiting({ rows, waiting })), waiting)
        : 0,
    [nextFilter, rows, waiting]
  )
  const { hiddenLevels } = applied
  return (
    <div className="flex min-h-0 flex-1">
      <FilterPane
        known={known}
        filters={applied}
        choices={filters}
        shown={shown}
        total={total}
        onChange={onChange}
      />
      <div className="flex min-w-0 flex-1 flex-col">
        <div className="flex shrink-0 border-b px-3 py-[9px]">
          <input
            ref={input}
            type="search"
            aria-label="Filter lines"
            placeholder="Filter lines"
            autoComplete="off"
            spellCheck={false}
            value={filters.text}
            onChange={(event) => onChange({ text: event.target.value })}
            className="h-[30px] w-[260px] rounded-lg bg-secondary px-2.5 placeholder:text-muted-foreground"
          />
        </div>
        {lastReadAt === undefined ? (
          <NoLines contact={contact} />
        ) : (
          <div className="relative flex min-h-0 flex-1 flex-col">
            <LineList
              ref={list}
              rows={shownRows}
              sources={rowSources}
              newLines={newLines}
              onFollow={onFollow}
              hasLines={shown > 0}
              isTinted={!(hiddenLevels.has("INFO") && hiddenLevels.has("none"))}
            />
            {shown === 0 && (
              <NoMatch
                filters={applied}
                sources={rowSources}
                total={total}
                input={input}
                onClear={() => onChange(noFilters)}
              />
            )}
          </div>
        )}
      </div>
    </div>
  )
}

function NoMatch({
  filters,
  sources,
  total,
  input,
  onClear,
}: {
  filters: Filters
  sources: string[]
  total: number
  input: RefObject<HTMLInputElement | null>
  onClear: () => void
}) {
  const button = useRef<HTMLButtonElement>(null)
  const hasOnlyText = !hidesSomething({ ...filters, text: "" }, sources)

  useLayoutEffect(() => {
    const element = button.current
    return () => {
      if (document.activeElement === element) {
        input.current?.focus()
      }
    }
  }, [input])

  return (
    <div className="flex min-h-40 flex-1 flex-col items-center justify-center gap-1.5 bg-quiet px-4 text-center">
      <p className="max-w-full text-base font-semibold wrap-anywhere">
        {hasOnlyText ? (
          <>
            No lines match "<bdi>{filters.text.trim()}</bdi>"
          </>
        ) : (
          "No lines match these filters"
        )}
      </p>
      <p className="text-muted-foreground">
        Filters search only the {formatLines(total)} on this page.
      </p>
      <button
        ref={button}
        type="button"
        onClick={() => {
          onClear()
          input.current?.focus()
        }}
        className="mt-2 h-[30px] rounded-lg bg-secondary px-2.5 hover:bg-accent"
      >
        Clear filters
      </button>
    </div>
  )
}

function summarize({ contact, sources }: Known) {
  switch (contact) {
    case "waiting":
      return "Loading lines"
    case "lost":
      return "Can't reach the tailer"
    case "live":
      return `Live, ${sources.length} ${sources.length === 1 ? "source" : "sources"}`
  }
}

function LastLine({
  known: { contact, clock },
  last,
}: {
  known: Known
  last?: number
}) {
  const look = "ml-auto text-muted-foreground"
  if (last !== undefined) {
    return (
      <p className={look}>
        Last line{" "}
        {contact === "live" ? (
          <span className="inline-block min-w-14">
            <Age time={last} clock={clock} />
          </span>
        ) : (
          `at ${formatTime(last)}`
        )}
      </p>
    )
  }
  if (contact === "waiting") {
    return null
  }
  return (
    <p className={look}>
      {contact === "live" ? "No lines yet" : "No lines received"}
    </p>
  )
}

function LostBanner({ last }: { last: number }) {
  return (
    <div
      role="alert"
      className="flex h-9 shrink-0 items-center gap-2.5 bg-foreground px-4 text-card"
    >
      <LostIcon />
      <strong className="font-semibold">Can't reach the tailer</strong>
      <span> Last lines from {formatDateAndTime(last)}</span>
    </div>
  )
}

function NoLines({ contact }: Pick<Known, "contact">) {
  switch (contact) {
    case "waiting":
      return null
    case "lost":
      return <NothingToShow>No lines to show</NothingToShow>
    case "live":
      return (
        <NothingToShow>
          <span className="flex flex-col items-center gap-1.5">
            <span>No lines yet</span>
            <span className="text-sm font-normal text-muted-foreground">
              Waiting for the first one.
            </span>
          </span>
        </NothingToShow>
      )
  }
}
