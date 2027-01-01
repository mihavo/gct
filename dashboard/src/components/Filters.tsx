import type { ReactNode } from "react"
import { useLostFocus, type Rows } from "@/components/RowList"

export type FilterOption<Value extends string> = {
  value: Value
  word: string
  count: number
  icon: ReactNode
}

type FiltersProps<Value extends string> = {
  label: string
  options: FilterOption<Value>[]
  total: number
  filter?: Value
  old: boolean
  onFilter: (filter?: Value) => void
}

export function Filters<Value extends string>({
  label,
  options,
  total,
  filter,
  old,
  onFilter,
}: FiltersProps<Value>) {
  return (
    <div
      role="group"
      aria-label={label}
      className="flex gap-0.5 rounded-lg bg-secondary p-0.5"
    >
      <Filter
        count={total}
        total={total}
        active={!filter}
        onClick={() => onFilter(undefined)}
      >
        All
      </Filter>
      {options.map(({ value, word, count, icon }) => (
        <Filter
          key={value}
          icon={icon}
          count={count}
          total={total}
          active={filter === value}
          onClick={() => onFilter(filter === value ? undefined : value)}
        >
          {old && (
            <span className="sr-only">{count === 1 ? "was " : "were "}</span>
          )}
          {word}
        </Filter>
      ))}
    </div>
  )
}

export function NoMatch({
  text,
  showAll,
  rows,
  onShowAll,
}: {
  text: ReactNode
  showAll: string
  rows: Rows
  onShowAll: () => void
}) {
  return (
    <div className="flex flex-col items-start gap-[3px] px-2 py-[22px]">
      <p className="font-semibold">{text}</p>
      <button
        ref={useLostFocus(rows)}
        type="button"
        onClick={onShowAll}
        className="min-h-7 rounded-sm font-medium text-ring"
      >
        {showAll}
      </button>
    </div>
  )
}

export function Toolbar({ children }: { children: ReactNode }) {
  return (
    <div className="flex min-h-[57px] shrink-0 flex-wrap items-center gap-x-5 gap-y-2.5 border-b px-4 py-[13px]">
      {children}
    </div>
  )
}

function Filter({
  icon,
  count,
  total,
  active,
  onClick,
  children,
}: {
  icon?: ReactNode
  count: number
  total: number
  active: boolean
  onClick: () => void
  children: ReactNode
}) {
  return (
    <button
      type="button"
      aria-pressed={active}
      onClick={onClick}
      className={`flex h-6 items-center gap-[5px] rounded-md px-[9px] text-xs whitespace-nowrap ${active ? "bg-active font-medium shadow-xs ring ring-border dark:shadow-none dark:ring-0" : "text-muted-foreground hover:text-foreground"}`}
    >
      {icon}
      <span
        className="text-right font-medium text-foreground"
        style={{ minWidth: `${String(total).length}ch` }}
      >
        {count}
      </span>{" "}
      <span>{children}</span>
    </button>
  )
}
