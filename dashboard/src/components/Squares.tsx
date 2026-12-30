import type { ReactNode } from "react"
import type { Named } from "@/names"

const mostColumns = 32

type SquaresProps<Item> = {
  label?: string
  items: Item[]
  selected?: Item
  describe: (item: Item) => string
  look: (item: Item) => string
  mark: (item: Item) => ReactNode
  isFaded: (item: Item) => boolean
  onPick: (name: string) => void
}

export function Squares<Item extends Named>({
  label,
  items,
  selected,
  describe,
  look,
  mark,
  isFaded,
  onPick,
}: SquaresProps<Item>) {
  const forScreenReaders = label
    ? { role: "group", "aria-label": label }
    : { "aria-hidden": true }
  return (
    <div
      {...forScreenReaders}
      className="grid shrink-0 auto-cols-[12px] grid-flow-col gap-[3px]"
      style={{ gridTemplateRows: `repeat(${rowsFor(items.length)}, 12px)` }}
    >
      {items.map((item) => {
        const outline =
          item === selected
            ? "outline-[1.5px] outline-foreground"
            : "outline-control hover:outline-[1.5px]"
        const description = describe(item)
        return (
          <button
            key={item.name}
            type="button"
            tabIndex={-1}
            title={description}
            aria-label={label && description}
            aria-current={(label && item === selected) || undefined}
            onMouseDown={(event) => event.preventDefault()}
            onClick={() => onPick(item.name)}
            className={`flex items-center justify-center rounded-[2.5px] outline-offset-1 ${look(item)} ${outline} ${isFaded(item) ? "opacity-[0.18]" : ""}`}
          >
            {mark(item)}
          </button>
        )
      })}
    </div>
  )
}

function rowsFor(count: number) {
  const rows = count <= 12 ? 2 : count <= 40 ? 3 : 4
  return Math.min(count, Math.max(rows, Math.ceil(count / mostColumns)))
}
