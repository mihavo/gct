import {
  useId,
  useLayoutEffect,
  useRef,
  useState,
  type FocusEvent,
  type KeyboardEvent,
  type RefObject,
} from "react"
import { groupTargets } from "@/checker/groups"
import { HealthFilters } from "@/checker/HealthFilters"
import type { StateWithRows } from "@/checker/pageState"
import { ResultBadge } from "@/checker/ResultBadge"
import { StatusSquares } from "@/checker/StatusSquares"
import { formatDuration } from "@/checker/times"
import { HealthShape } from "@/components/icons"
import type { Health, Target } from "@/targets"

type LostFocus = RefObject<{ row?: string } | undefined>

type RowProps = {
  selected?: Target
  tabStop?: string
  onSelect: (name: string) => void
  lostFocus: LostFocus
  old: boolean
  when: (time: number) => string
}

export function TargetList({
  targets,
  stateName,
  ...props
}: {
  targets: Target[]
  stateName: StateWithRows["name"]
} & Omit<RowProps, "tabStop" | "lostFocus">) {
  const { selected, onSelect, old } = props
  const [filter, setFilter] = useState<Health>()
  const [lastFocused, setLastFocused] = useState<string>()
  const groups = groupTargets(
    targets.filter(({ health }) => !filter || health === filter)
  )
  const list = useRef<HTMLElement>(null)
  const lostFocus: LostFocus = useRef(undefined)
  const inOrder = groups.flatMap((group) =>
    group.targets.map(({ name }) => name)
  )
  const inOrderBefore = useRef(inOrder)
  const isShown = (name?: string) => name !== undefined && inOrder.includes(name)
  const tabStop = [selected?.name, lastFocused].find(isShown) ?? inOrder[0]
  const order = JSON.stringify(
    groups.map(({ title, targets }) => [title, targets.map(({ name }) => name)])
  )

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
      [row, selected?.name, ...neighborsOf(row, before)].find(isShown) ??
      tabStop
    if (name === undefined) {
      list.current!.querySelector("button")?.focus()
    } else {
      rowsOf(list.current!)[inOrder.indexOf(name)].focus({
        preventScroll: true,
      })
      showFocus(list.current!)
    }
  })

  useLayoutEffect(
    () => showFocus(list.current!),
    [order, targets.length, selected?.name, stateName]
  )

  function changeFilter(health?: Health) {
    if (health !== filter) {
      list.current!.scrollTop = 0
      setFilter(health)
    }
  }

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

  return (
    <div className="flex min-w-0 flex-1 flex-col border-r">
      <div className="flex min-h-[57px] shrink-0 flex-wrap items-center gap-x-5 gap-y-2.5 border-b px-4 py-[13px]">
        <StatusSquares
          targets={targets}
          selected={selected}
          filter={filter}
          old={old}
          onPick={pick}
        />
        <HealthFilters
          targets={targets}
          filter={filter}
          old={old}
          onFilter={changeFilter}
        />
      </div>
      <section
        ref={list}
        aria-label="Targets"
        onKeyDown={followKeys}
        onFocus={followFocus}
        className="min-h-0 flex-1 overflow-y-auto px-2 pb-3 [scrollbar-color:var(--border)_transparent] [scrollbar-width:thin]"
      >
        {groups.map((group) => (
          <TargetGroup
            key={group.title}
            title={old ? group.oldTitle : group.title}
            targets={group.targets}
            tabStop={tabStop}
            lostFocus={lostFocus}
            {...props}
          />
        ))}
        {filter && targets.length > 0 && inOrder.length === 0 && (
          <NoMatch
            filter={filter}
            old={old}
            lostFocus={lostFocus}
            onShowAll={() => changeFilter(undefined)}
          />
        )}
      </section>
    </div>
  )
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

function useLostFocus(lostFocus: LostFocus, row?: string) {
  const button = useRef<HTMLButtonElement>(null)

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

function NoMatch({
  filter,
  old,
  lostFocus,
  onShowAll,
}: {
  filter: Health
  old: boolean
  lostFocus: LostFocus
  onShowAll: () => void
}) {
  return (
    <div className="flex flex-col items-start gap-[3px] px-2 py-[22px]">
      <p className="font-semibold">
        {old ? `No targets were ${filter}` : `No ${filter} targets`}
      </p>
      <button
        ref={useLostFocus(lostFocus)}
        type="button"
        onClick={onShowAll}
        className="min-h-7 rounded-sm font-medium text-ring"
      >
        Show all targets
      </button>
    </div>
  )
}

function TargetGroup({
  title,
  targets,
  ...props
}: { title: string; targets: Target[] } & RowProps) {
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
        {targets.map((target) => (
          <TargetRow key={target.name} target={target} {...props} />
        ))}
      </ul>
    </>
  )
}

function TargetRow({
  target,
  selected,
  tabStop,
  onSelect,
  lostFocus,
  old,
  when,
}: { target: Target } & RowProps) {
  const { name, health, result, status, duration_ms, probed_at } = target
  const isSelected = target === selected
  const id = useId()
  const button = useLostFocus(lostFocus, name)

  return (
    <li
      className={`relative grid h-9 grid-cols-[12px_minmax(0,1.5fr)_minmax(0,1fr)_96px_96px] items-center gap-2.5 rounded-[7px] px-2 ${isSelected ? "bg-accent" : "hover:bg-hover"}`}
    >
      <HealthShape health={health} old={old} />
      <span id={`${id}-health`} className="sr-only">
        {old ? `was ${health}` : health}
      </span>
      <button
        ref={button}
        id={`${id}-name`}
        type="button"
        title={name}
        tabIndex={name === tabStop ? 0 : -1}
        aria-current={isSelected || undefined}
        aria-labelledby={`${id}-name ${id}-health ${id}-result`}
        aria-describedby={`${id}-duration ${id}-time`}
        onClick={(event) => {
          event.currentTarget.focus()
          onSelect(name)
        }}
        className="scroll-my-11 truncate text-left font-medium outline-none after:absolute after:inset-0 after:rounded-[7px] focus-visible:after:outline-2 focus-visible:after:-outline-offset-2 focus-visible:after:outline-ring"
      >
        {name}
      </button>
      <ResultBadge
        id={`${id}-result`}
        result={result}
        status={status}
        old={old}
      />
      <span
        id={`${id}-duration`}
        className="text-right text-xs text-muted-foreground"
      >
        {formatDuration(duration_ms)}
      </span>
      <span
        id={`${id}-time`}
        className="text-right text-xs text-muted-foreground"
      >
        {probed_at === undefined ? "-" : when(Date.parse(probed_at))}
      </span>
    </li>
  )
}
