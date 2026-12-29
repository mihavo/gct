import { memo, useEffect, useLayoutEffect, useRef } from "react"
import type { Line } from "@/tailer/stream"
import "@/tailer/lines.css"

const endPx = 4

export function LineList({
  lines,
  sources,
}: {
  lines: Line[]
  sources: string[]
}) {
  const list = useRef<HTMLElement>(null)
  const following = useRef(true)

  function follow() {
    if (list.current && following.current) {
      list.current.scrollTop = list.current.scrollHeight
    }
  }

  useLayoutEffect(follow)
  useEffect(() => {
    window.addEventListener("resize", follow)
    return () => window.removeEventListener("resize", follow)
  }, [])

  return (
    <section
      ref={list}
      aria-label="Lines"
      tabIndex={0}
      className="min-h-0 flex-1 overflow-auto"
      onScroll={({ currentTarget: { scrollHeight, scrollTop, clientHeight } }) => {
        following.current = scrollHeight - scrollTop - clientHeight <= endPx
      }}
    >
      <Rows
        lines={lines}
        sourceLength={Math.max(0, ...sources.map(({ length }) => length))}
      />
    </section>
  )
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
