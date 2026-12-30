import { cn } from "cn"
import {
  Component,
  createRef,
  Fragment,
  memo,
  useCallback,
  useState,
} from "react"
import { formatCount } from "@/tailer/FilterPane"
import { decideFollowing } from "@/tailer/following"
import { DownIcon, OpenIcon } from "@/tailer/icons"
import { toggle, type ShownRound, type ShownRow } from "@/tailer/filters"
import { isGap, isRound, type Gap } from "@/tailer/pageState"
import type { Field, Level } from "@/tailer/parts"
import { resultCell, splitTarget } from "@/tailer/rounds"
import type { Line } from "@/tailer/stream"
import "@/tailer/lines.css"

type Props = {
  rows: ShownRow[]
  sources: string[]
  newLines: number
  hasLines: boolean
  isTinted: boolean
  onFollow: (isFollowing: boolean) => void
}

type Before = { wasShown: boolean; hadFocus: boolean }

export class LineList extends Component<Props> {
  list = createRef<HTMLElement>()
  button = createRef<HTMLButtonElement>()
  following = true
  position = 0
  listTop = 0
  hasLines = false
  hasJumped = false

  componentDidMount() {
    this.hasLines = this.props.hasLines
    window.addEventListener("resize", this.followAfterResize)
    this.holdPlace(false)
    this.follow()
  }

  getSnapshotBeforeUpdate(): Before {
    this.notePosition()
    const { activeElement } = document
    return {
      wasShown: this.measure() !== undefined,
      hadFocus: activeElement !== null && activeElement === this.button.current,
    }
  }

  componentDidUpdate(_props: Props, _state: unknown, before: Before) {
    this.hasLines = this.props.hasLines
    this.holdPlace(before.wasShown)
    this.follow()
    if ((this.hasJumped || before.hadFocus) && !this.button.current) {
      this.hasJumped = false
      this.list.current?.focus({ preventScroll: true })
    }
  }

  componentWillUnmount() {
    window.removeEventListener("resize", this.followAfterResize)
  }

  measure() {
    const list = this.list.current
    return list && this.hasLines && list.clientHeight > 0 ? list : undefined
  }

  notePosition = () => {
    const list = this.measure()
    if (!list) {
      return
    }
    const { scrollTop, clientHeight, scrollHeight } = list
    const isFollowing = decideFollowing(this.following, this.position, {
      top: scrollTop,
      height: clientHeight,
      length: scrollHeight,
    })
    this.position = scrollTop
    this.listTop = list.getBoundingClientRect().top
    this.setFollowing(isFollowing)
  }

  setFollowing(isFollowing: boolean) {
    if (isFollowing !== this.following) {
      this.following = isFollowing
      this.props.onFollow(isFollowing)
    }
  }

  holdPlace(wasShown: boolean) {
    const list = this.measure()
    if (this.following || !list) {
      return
    }
    const shift = list.getBoundingClientRect().top - this.listTop
    if (shift !== 0 || !wasShown) {
      this.position += shift
      list.scrollTop = this.position
    }
    this.notePosition()
  }

  follow() {
    const list = this.list.current
    if (list && this.following) {
      list.scrollTop = list.scrollHeight
      this.position = list.scrollTop
    }
  }

  followAfterResize = () => {
    this.notePosition()
    this.follow()
  }

  jump = () => {
    this.notePosition()
    this.hasJumped = true
    this.setFollowing(true)
  }

  render() {
    const { rows, sources, newLines, hasLines, isTinted } = this.props
    return (
      <>
        {newLines > 0 && (
          <button
            ref={this.button}
            type="button"
            onClick={this.jump}
            className="absolute right-[22px] bottom-3 z-10 flex h-8 items-center gap-2 rounded-full bg-primary px-3.5 font-semibold text-primary-foreground shadow-md outline-offset-2"
          >
            <DownIcon />
            {formatCount(newLines)} new {newLines === 1 ? "line" : "lines"}
          </button>
        )}
        <section
          ref={this.list}
          aria-label="Lines"
          tabIndex={0}
          hidden={rows.length === 0}
          className={cn("@container min-h-0 overflow-auto", hasLines && "flex-1")}
          onScroll={this.notePosition}
        >
          <Rows
            rows={rows}
            sourceLength={Math.max(0, ...sources.map(({ length }) => length))}
            isTinted={isTinted}
          />
        </section>
      </>
    )
  }
}

const Rows = memo(function Rows({
  rows,
  sourceLength,
  isTinted,
}: {
  rows: ShownRow[]
  sourceLength: number
  isTinted: boolean
}) {
  const [open, setOpen] = useState<ReadonlySet<string>>(new Set())
  const toggleRound = useCallback(
    (id: string) => setOpen((open) => toggle(open, id)),
    []
  )
  return (
    <ol className="log-lines w-max min-w-full py-2">
      {rows.map((row) => {
        if (isGap(row)) {
          return <GapRow key={row.id} missing={row.missing} />
        }
        return isRound(row) ? (
          <RoundRow
            key={row.id}
            round={row}
            sourceLength={sourceLength}
            isOpen={open.has(row.id)}
            onToggle={toggleRound}
          />
        ) : (
          <LineRow
            key={row.id}
            line={row}
            sourceLength={sourceLength}
            isTinted={isTinted}
          />
        )
      })}
    </ol>
  )
})

function GapRow({ missing }: Pick<Gap, "missing">) {
  const dashes = "flex-1 border-t border-dashed border-control"
  return (
    <li className="sticky left-0 flex h-9 w-[100cqw] items-center gap-9 px-3.5 font-sans font-medium">
      <span className={dashes} />
      {describeGap(missing)}
      <span className={dashes} />
    </li>
  )
}

function describeGap(missing: Gap["missing"]) {
  if (missing === "unknown") {
    return "The tailer was restarted, lines may be missing"
  }
  return missing === 1
    ? "1 line is missing"
    : `${missing.toLocaleString("en-US")} lines are missing`
}

const levelLooks: Record<Level, { row?: string; label: string }> = {
  INFO: { label: "mr-[2ch] text-muted-foreground" },
  WARN: {
    row: "bg-unknown-soft",
    label: "mr-[2ch] rounded-[3px] font-bold text-unknown ring-1 ring-current",
  },
  ERROR: {
    row: "bg-destructive-soft",
    label:
      "mr-[1ch] rounded-[3px] font-bold text-destructive-text ring-1 ring-current",
  },
}

const LineRow = memo(function LineRow({
  line: { source, parts, cut },
  sourceLength,
  isTinted,
}: {
  line: Line
  sourceLength: number
  isTinted: boolean
}) {
  const { time, level, message, fields } = parts
  return (
    <li className={cn("h-[22px] pr-4 pl-8", isTinted && level && levelLooks[level].row)}>
      <SourceName name={source} length={sourceLength} />{" "}
      {time && <span className="text-muted-foreground">{time}</span>}
      {time && " "}
      {level && <span className={levelLooks[level].label}>{level}</span>}
      {level && " "}
      <bdi className={cn(!time && "ml-[20ch]")}>{message}</bdi>
      {fields.length > 0 && " "}
      <Fields fields={fields} />
      {cut && <CutLabel />}
    </li>
  )
})

function SourceName({ name, length }: { name: string; length: number }) {
  return (
    <span
      className="mr-5 inline-block font-medium"
      style={{ minWidth: `${length}ch` }}
    >
      {name}
    </span>
  )
}

function CutLabel() {
  return (
    <span className="sticky right-0 ml-2 inline-block bg-secondary px-2 font-sans">
      Cut at 16 KB
    </span>
  )
}

const RoundRow = memo(function RoundRow({
  round,
  round: { id, source, time, lines, columns, matches },
  sourceLength,
  isOpen,
  onToggle,
}: {
  round: ShownRound
  sourceLength: number
  isOpen: boolean
  onToggle: (id: string) => void
}) {
  return (
    <li className={cn(isOpen && "bg-secondary pb-2")}>
      <button
        type="button"
        aria-expanded={isOpen}
        onClick={() => onToggle(id)}
        className="relative block h-[22px] w-full cursor-pointer pr-4 pl-8 text-left"
      >
        <span className="absolute inset-y-0 left-3 flex items-center">
          <OpenIcon isOpen={isOpen} />
        </span>
        <SourceName name={source} length={sourceLength} />{" "}
        <span className="font-medium">
          round at {time}
          <RoundResult round={round} />
        </span>
      </button>
      {isOpen &&
        (matches ?? lines).map((line, index) => (
          <div key={line.id} className="h-[22px] pr-4 pl-8">
            {columns && (matches || index > 1) ? (
              <TargetCells text={line.text} columns={columns} />
            ) : (
              <span className="text-muted-foreground">{line.text}</span>
            )}
            {line.cut && <CutLabel />}
          </div>
        ))}
    </li>
  )
})

function RoundResult({
  round: { result, matches, columns = [] },
}: {
  round: ShownRound
}) {
  if (!matches) {
    return result && `, ${result}`
  }
  if (matches.length > 1) {
    return `, ${matches.length} targets match`
  }
  const cells = splitTarget(matches[0].text, columns) ?? []
  return (
    <>
      , <bdi>{cells[0]?.trimEnd()}</bdi> {cells[resultCell]?.trimEnd()}
    </>
  )
}

function TargetCells({ text, columns }: { text: string; columns: number[] }) {
  const cells = splitTarget(text, columns)
  if (!cells) {
    return text
  }
  return cells.map((cell, index) => {
    const text = cell.trimEnd()
    const isBold = index === resultCell && text !== "OK"
    return (
      <Fragment key={index}>
        <bdi className={cn(index === 0 && "font-medium", isBold && "font-bold")}>
          {text}
        </bdi>
        {cell.slice(text.length)}
      </Fragment>
    )
  })
}

function Fields({ fields }: { fields: Field[] }) {
  const firstId = fields.findIndex(isRequestId)
  const afterId = fields.findIndex(
    (field, index) => index > firstId && !isRequestId(field)
  )
  if (firstId === -1 || afterId === -1) {
    return <FieldsAsWritten fields={fields} />
  }
  return (
    <>
      <FieldsAsWritten fields={fields.slice(0, firstId)} />
      {firstId > 0 && " "}
      <bdi dir="rtl">
        <bdi dir="ltr">
          <FieldsAsWritten fields={fields.slice(firstId, afterId)} />
        </bdi>{" "}
        <bdi dir="ltr">
          <Fields fields={fields.slice(afterId)} />
        </bdi>
      </bdi>
    </>
  )
}

function FieldsAsWritten({ fields }: { fields: Field[] }) {
  return fields.map((field, index) => (
    <Fragment key={index}>
      {index > 0 && " "}
      <span className="text-muted-foreground">
        {field.key}={isRequestId(field) && field.value}
      </span>
      {!isRequestId(field) && field.value}
    </Fragment>
  ))
}

function isRequestId({ key }: Field) {
  return key === "RequestID"
}
