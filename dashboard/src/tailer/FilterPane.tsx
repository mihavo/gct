import { useId, type ReactNode } from "react"
import { Age } from "@/tailer/Age"
import {
  hidesSomething,
  levelChoices,
  toggle,
  type Filters,
  type LevelChoice,
} from "@/tailer/filters"
import { CheckIcon, EyeIcon } from "@/tailer/icons"
import { keptLines, type Known } from "@/tailer/pageState"
import { formatTime } from "@/tailer/times"

type FilterPaneProps = {
  known: Known
  filters: Filters
  choices: Filters
  shown: number
  total: number
  onChange: (changes: Partial<Filters>) => void
}

export function FilterPane({
  known,
  filters,
  choices: { hiddenSources, hiddenLevels },
  shown,
  total,
  onChange,
}: FilterPaneProps) {
  return (
    <section
      aria-label="Filters"
      className="flex w-[232px] shrink-0 flex-col border-r px-2.5 pt-4 pb-3"
    >
      <div className="min-h-0 flex-1 overflow-y-auto [scrollbar-width:thin]">
        <Choices title="Sources">
          {known.sources.map((source) => (
            <Choice
              key={source}
              isOn={!hiddenSources.has(source)}
              icon={<EyeIcon isOpen={!hiddenSources.has(source)} />}
              note={<LastRead known={known} source={source} />}
              onClick={() =>
                onChange({ hiddenSources: toggle(hiddenSources, source) })
              }
            >
              {source}
            </Choice>
          ))}
        </Choices>
        <Choices title="Levels">
          {levelChoices.map((level) => (
            <Choice
              key={level}
              isOn={!hiddenLevels.has(level)}
              icon={!hiddenLevels.has(level) && <CheckIcon />}
              onClick={() =>
                onChange({ hiddenLevels: toggle(hiddenLevels, level) })
              }
            >
              {nameLevel(level)}
            </Choice>
          ))}
        </Choices>
      </div>
      <p className="shrink-0 px-2 pt-3 text-xs text-balance text-muted-foreground">
        {hidesSomething(filters, known.rowSources) && `${formatCount(shown)} of `}
        {formatLines(total)}, keeps the latest {formatCount(keptLines)}
      </p>
    </section>
  )
}

function Choices({ title, children }: { title: string; children: ReactNode }) {
  const titleId = useId()
  return (
    <div role="group" aria-labelledby={titleId} className="mb-3">
      <h2
        id={titleId}
        className="px-2 pb-2 text-xs font-medium text-muted-foreground"
      >
        {title}
      </h2>
      <ul role="list" className="flex flex-col gap-[3px]">
        {children}
      </ul>
    </div>
  )
}

function Choice({
  isOn,
  icon,
  note,
  onClick,
  children,
}: {
  isOn: boolean
  icon: ReactNode
  note?: ReactNode
  onClick: () => void
  children: string
}) {
  const noteId = useId()
  return (
    <li className="relative flex h-[30px] items-center gap-2 rounded-md px-2 hover:bg-hover">
      <span className="flex size-3.5 shrink-0 items-center">{icon}</span>
      <button
        type="button"
        aria-pressed={isOn}
        aria-describedby={note ? noteId : undefined}
        title={children}
        onClick={onClick}
        className={`min-w-0 flex-1 truncate text-left outline-none after:absolute after:inset-0 after:rounded-md focus-visible:after:outline-2 focus-visible:after:-outline-offset-2 focus-visible:after:outline-ring ${isOn ? "font-medium" : "text-muted-foreground"}`}
      >
        {children}
      </button>
      {note && (
        <span
          id={noteId}
          className="ml-auto shrink-0 text-xs text-muted-foreground"
        >
          {note}
        </span>
      )}
    </li>
  )
}

function LastRead({
  known: { contact, clock, lastReadBySource },
  source,
}: {
  known: Known
  source: string
}) {
  const last = lastReadBySource.get(source)
  if (last === undefined) {
    return "no lines"
  }
  return contact === "live" ? (
    <Age time={last} clock={clock} />
  ) : (
    `at ${formatTime(last)}`
  )
}

function nameLevel(level: LevelChoice) {
  return level === "none" ? "No level" : level
}

export function formatLines(count: number) {
  return `${formatCount(count)} ${count === 1 ? "line" : "lines"}`
}

export function formatCount(count: number) {
  return count.toLocaleString("en-US")
}
