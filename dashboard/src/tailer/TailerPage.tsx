import { NothingToShow, PagePanel } from "@/components/PagePanel"
import { Badge } from "@/components/ui/badge"
import { LostIcon } from "@/tailer/icons"
import { LineList } from "@/tailer/LineList"
import { findLastLine, type Clock, type Known } from "@/tailer/pageState"
import {
  formatAge,
  formatDateAndTime,
  formatTime,
  useNow,
} from "@/tailer/times"
import { useLines } from "@/tailer/useLines"

export function TailerPage() {
  const known = useLines()
  const { contact, sources, rows } = known
  const last = findLastLine(rows)?.readAt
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
      {last !== undefined ? (
        <LineList rows={rows} sources={sources} />
      ) : (
        <NoLines contact={contact} />
      )}
    </PagePanel>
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
          <Age time={last} clock={clock} />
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

function Age({ time, clock }: { time: number; clock: Clock }) {
  const now = useNow()
  const sinceClock = Math.max(0, now - clock.at)
  return (
    <span className="inline-block min-w-14">
      {formatAge(clock.now + sinceClock - time)}
    </span>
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
