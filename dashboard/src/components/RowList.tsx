import {
  useId,
  useLayoutEffect,
  useRef,
  useState,
  type ComponentProps,
  type FocusEvent,
  type KeyboardEvent,
  type ReactNode,
  type RefObject,
} from "react"

export type LostFocus = RefObject<{ row?: string } | undefined>

type RowsProps = {
  groups: { title: string; names: string[] }[]
  selected?: string
  layout: string
  onSelect: (name: string) => void
}

export type Rows = ReturnType<typeof useRows>

export function useRows({ groups, selected, layout, onSelect }: RowsProps) {
  const [lastFocused, setLastFocused] = useState<string>()
  const list = useRef<HTMLElement>(null)
  const lostFocus: LostFocus = useRef(undefined)
  const inOrder = groups.flatMap(({ names }) => names)
  const inOrderBefore = useRef(inOrder)
  const isShown = (name?: string) => name !== undefined && inOrder.includes(name)
  const tabStop = [selected, lastFocused].find(isShown) ?? inOrder[0]
  const order = JSON.stringify(groups)

  useLayoutEffect(() => {
    const before = inOrderBefore.current
    inOrderBefore.current = inOrder
    if (!lostFocus.current) {
      return
    }
    const { row } = lostFocus.current
    lostFocus.current = undefined
    if (document.activeElement !== document.body) {
      return
    }
    const name =
      [row, selected, ...neighborsOf(row, before)].find(isShown) ?? tabStop
    if (name === undefined) {
      list.current!.querySelector("button")?.focus()
    } else {
      rowsOf(list.current!)[inOrder.indexOf(name)].focus({
        preventScroll: true,
      })
      showFocus(list.current!)
    }
  })

  useLayoutEffect(() => showFocus(list.current!), [order, selected, layout])

  function pick(name: string) {
    onSelect(name)
    const row = rowsOf(list.current!)[inOrder.indexOf(name)]
    row?.focus({ preventScroll: true, focusVisible: false })
    row?.scrollIntoView(nearest)
  }

  function followFocus(event: FocusEvent<HTMLElement>) {
    const index = rowsOf(event.currentTarget).findIndex(
      (row) => row === event.target
    )
    if (index !== -1) {
      setLastFocused(inOrder[index])
    }
  }

  function followKeys(event: KeyboardEvent<HTMLElement>) {
    if (event.altKey || event.ctrlKey || event.metaKey || event.shiftKey) {
      return
    }
    const rows = rowsOf(event.currentTarget)
    const from = rows.findIndex((row) => row === event.target)
    const to = {
      ArrowDown: Math.min(from + 1, rows.length - 1),
      ArrowUp: Math.max(from - 1, 0),
      Home: 0,
      End: rows.length - 1,
    }[event.key]
    if (from === -1 || to === undefined) {
      return
    }
    event.preventDefault()
    rows[to].focus({ preventScroll: true })
    onSelect(inOrder[to])
  }

  return { list, lostFocus, tabStop, onSelect, pick, followFocus, followKeys }
}

export function RowList({
  label,
  rows,
  className = "",
  children,
}: {
  label: string
  rows: Rows
  className?: string
  children: ReactNode
}) {
  return (
    <section
      ref={rows.list}
      aria-label={label}
      onKeyDown={rows.followKeys}
      onFocus={rows.followFocus}
      className={`min-h-0 flex-1 overflow-y-auto px-2 pb-3 [scrollbar-color:var(--border)_transparent] [scrollbar-width:thin] ${className}`}
    >
      {children}
    </section>
  )
}

export function RowGroup({
  title,
  children,
}: {
  title: string
  children: ReactNode
}) {
  const titleId = useId()
  return (
    <>
      <h2
        id={titleId}
        className="px-2 pt-2.5 pb-1.5 text-xs font-medium text-muted-foreground"
      >
        {title}
      </h2>
      <ul role="list" aria-labelledby={titleId}>
        {children}
      </ul>
    </>
  )
}

export function RowButton({
  name,
  isSelected,
  rows,
  ...props
}: {
  name: string
  isSelected: boolean
  rows: Rows
} & Pick<ComponentProps<"button">, "id" | "aria-labelledby" | "aria-describedby">) {
  return (
    <button
      ref={useLostFocus(rows, name)}
      {...props}
      type="button"
      title={name}
      tabIndex={name === rows.tabStop ? 0 : -1}
      aria-current={isSelected || undefined}
      onClick={(event) => {
        event.currentTarget.focus()
        rows.onSelect(name)
      }}
      className="scroll-my-11 truncate text-left font-medium outline-none after:absolute after:inset-0 after:rounded-[7px] focus-visible:after:outline-2 focus-visible:after:-outline-offset-2 focus-visible:after:outline-ring"
    >
      {name}
    </button>
  )
}

export function useLostFocus<Focused extends HTMLElement = HTMLButtonElement>(
  { lostFocus }: { lostFocus: LostFocus },
  row?: string
) {
  const button = useRef<Focused>(null)

  useLayoutEffect(() => {
    const element = button.current
    return () => {
      if (document.activeElement === element) {
        lostFocus.current = { row }
      }
    }
  }, [lostFocus, row])

  return button
}

const nearest = { block: "nearest", container: "nearest" } as const

function rowsOf(list: HTMLElement) {
  return Array.from(list.querySelectorAll<HTMLButtonElement>("li button"))
}

function showFocus(list: HTMLElement) {
  list.querySelector(":focus-visible")?.scrollIntoView(nearest)
}

function neighborsOf(name: string | undefined, inOrder: string[]) {
  const index = inOrder.findIndex((other) => other === name)
  return [...inOrder.slice(index + 1), ...inOrder.slice(0, index + 1).reverse()]
}
