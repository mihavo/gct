import { cn } from "cn"
import { Component, createRef, Fragment, memo, useState } from "react"
import { OpenIcon } from "@/tailer/icons"
import { isGap, isRound, type Gap, type Row } from "@/tailer/pageState"
import type { Field, Level } from "@/tailer/parts"
import { splitTarget, type Round } from "@/tailer/rounds"
import type { Line } from "@/tailer/stream"
import "@/tailer/lines.css"

const endPx = 4
const resultCell = 3

type Props = { rows: Row[]; sources: string[] }

export class LineList extends Component<Props> {
  list = createRef<HTMLElement>()
  following = true
  position = 0

  componentDidMount() {
    window.addEventListener("resize", this.followAfterResize)
    this.follow()
  }

  getSnapshotBeforeUpdate() {
    this.notePosition()
    return null
  }

  componentDidUpdate() {
    this.follow()
  }

  componentWillUnmount() {
    window.removeEventListener("resize", this.followAfterResize)
  }

  notePosition = () => {
    const list = this.list.current
    if (!list || list.clientHeight === 0 || list.scrollTop === this.position) {
      return
    }
    this.position = list.scrollTop
    this.following =
      list.scrollHeight - list.scrollTop - list.clientHeight <= endPx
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

  render() {
    const { rows, sources } = this.props
    return (
      <section
        ref={this.list}
        aria-label="Lines"
        tabIndex={0}
        className="@container min-h-0 flex-1 overflow-auto"
        onScroll={this.notePosition}
      >
        <Rows
          rows={rows}
          sourceLength={Math.max(0, ...sources.map(({ length }) => length))}
        />
      </section>
    )
  }
}

const Rows = memo(function Rows({
  rows,
  sourceLength,
}: {
  rows: Row[]
  sourceLength: number
}) {
  return (
    <ol className="log-lines w-max min-w-full py-2">
      {rows.map((row) => {
        if (isGap(row)) {
          return <GapRow key={row.id} missing={row.missing} />
        }
        return isRound(row) ? (
          <RoundRow key={row.id} round={row} sourceLength={sourceLength} />
        ) : (
          <LineRow key={row.id} line={row} sourceLength={sourceLength} />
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
}: {
  line: Line
  sourceLength: number
}) {
  const { time, level, message, fields } = parts
  return (
    <li className={cn("h-[22px] pr-4 pl-8", level && levelLooks[level].row)}>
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
  round: { source, time, lines, columns, result },
  sourceLength,
}: {
  round: Round
  sourceLength: number
}) {
  const [isOpen, setIsOpen] = useState(false)
  return (
    <li className={cn(isOpen && "bg-secondary pb-2")}>
      <button
        type="button"
        aria-expanded={isOpen}
        onClick={() => setIsOpen(!isOpen)}
        className="relative block h-[22px] w-full cursor-pointer pr-4 pl-8 text-left"
      >
        <span className="absolute inset-y-0 left-3 flex items-center">
          <OpenIcon isOpen={isOpen} />
        </span>
        <SourceName name={source} length={sourceLength} />{" "}
        <span className="font-medium">
          round at {time}
          {result && `, ${result}`}
        </span>
      </button>
      {isOpen &&
        lines.map((line, index) => (
          <div key={line.id} className="h-[22px] pr-4 pl-8">
            {columns && index > 1 ? (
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
