import { Component, createRef, memo } from "react"
import type { Line } from "@/tailer/stream"
import "@/tailer/lines.css"

const endPx = 4

type Props = { lines: Line[]; sources: string[] }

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
    const { lines, sources } = this.props
    return (
      <section
        ref={this.list}
        aria-label="Lines"
        tabIndex={0}
        className="min-h-0 flex-1 overflow-auto"
        onScroll={this.notePosition}
      >
        <Rows
          lines={lines}
          sourceLength={Math.max(0, ...sources.map(({ length }) => length))}
        />
      </section>
    )
  }
}

const Rows = memo(function Rows({
  lines,
  sourceLength,
}: {
  lines: Line[]
  sourceLength: number
}) {
  return (
    <ol className="log-lines w-max min-w-full py-2">
      {lines.map((line) => (
        <Row key={line.id} line={line} sourceLength={sourceLength} />
      ))}
    </ol>
  )
})

const Row = memo(function Row({
  line: { source, text, cut },
  sourceLength,
}: {
  line: Line
  sourceLength: number
}) {
  return (
    <li className="h-[22px] px-4">
      <span
        className="mr-5 inline-block font-medium"
        style={{ minWidth: `${sourceLength}ch` }}
      >
        {source}
      </span>{" "}
      <bdi>{text}</bdi>
      {cut && (
        <span className="sticky right-0 ml-2 inline-block bg-secondary px-2 font-sans">
          Cut at 16 KB
        </span>
      )}
    </li>
  )
})
