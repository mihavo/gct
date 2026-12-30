import { cn } from "cn"
import { Component, createRef, Fragment, memo } from "react"
import { isGap, type Gap, type Row } from "@/tailer/pageState"
import type { Field, Level } from "@/tailer/parts"
import type { Line } from "@/tailer/stream"
import "@/tailer/lines.css"

const endPx = 4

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
      {rows.map((row) =>
        isGap(row) ? (
          <GapRow key={row.id} missing={row.missing} />
        ) : (
          <LineRow key={row.id} line={row} sourceLength={sourceLength} />
        )
      )}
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
    <li className={cn("h-[22px] px-4", level && levelLooks[level].row)}>
      <span
        className="mr-5 inline-block font-medium"
        style={{ minWidth: `${sourceLength}ch` }}
      >
        {source}
      </span>{" "}
      {time && <span className="text-muted-foreground">{time}</span>}
      {time && " "}
      {level && <span className={levelLooks[level].label}>{level}</span>}
      {level && " "}
      <bdi className={cn(!time && "ml-[20ch]")}>{message}</bdi>
      {fields.length > 0 && " "}
      <Fields fields={fields} />
      {cut && (
        <span className="sticky right-0 ml-2 inline-block bg-secondary px-2 font-sans">
          Cut at 16 KB
        </span>
      )}
    </li>
  )
})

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
