import type { Filters } from "@/tailer/filters"
import type { ModelRow } from "./rounds-model"

export type Choices = Pick<Filters, "text"> & {
  hiddenSources: ReadonlySet<string>
  hiddenLevels: ReadonlySet<string>
}

export function findShown(
  row: ModelRow,
  { text, hiddenSources, hiddenLevels }: Choices,
  sources: string[]
) {
  if (row.kind === "gap") {
    return []
  }
  const { source, texts: lines } = row
  const has = (line: string) =>
    line.toLowerCase().includes(text.trim().toLowerCase())
  const [, found] = lines[0].match(/^[\d/]+ [\d:]+ (INFO|WARN|ERROR) /) ?? []
  const level = (row.kind === "line" && found) || "none"
  const isHidden = sources.includes(source) && hiddenSources.has(source)
  if (isHidden || hiddenLevels.has(level)) {
    return []
  }
  const all = [...lines.keys()]
  if (row.kind === "line" || has(lines[0])) {
    return has(lines[0]) ? all : []
  }
  const end = row.result ? lines.length - 1 : lines.length
  const targets = all.slice(2, end).filter((index) => has(lines[index]))
  if (targets.length > 0) {
    return targets
  }
  return row.result && has(lines.at(-1)!) ? all : []
}
