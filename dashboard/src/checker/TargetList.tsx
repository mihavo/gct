import {
  useId,
  useLayoutEffect,
  useRef,
  type KeyboardEvent,
  type RefObject,
} from "react"
import { groupTargets } from "@/checker/groups"
import type { StateWithRows } from "@/checker/pageState"
import { ResultBadge } from "@/checker/ResultBadge"
import { formatDuration } from "@/checker/times"
import { HealthShape } from "@/components/icons"
import type { Target } from "@/targets"

type RowProps = {
  selected?: Target
  onSelect: (name: string) => void
  lostFocus: RefObject<string | undefined>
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
} & Omit<RowProps, "lostFocus">) {
  const { selected, onSelect, old } = props
  const groups = groupTargets(targets)
  const list = useRef<HTMLElement>(null)
  const lostFocus = useRef<string>(undefined)
  const inOrder = groups.flatMap((group) => group.targets)
  const order = JSON.stringify(
    groups.map(({ title, targets }) => [title, targets.map(({ name }) => name)])
  )

  useLayoutEffect(() => {
    if (lostFocus.current === undefined) {
      return
    }
    const lost = inOrder.find((target) => target.name === lostFocus.current)
    const target = lost ?? selected
    lostFocus.current = undefined
    if (target) {
      rowsOf(list.current!)[inOrder.indexOf(target)].focus({
        preventScroll: true,
      })
      showFocus(list.current!)
    }
  })

  useLayoutEffect(
    () => showFocus(list.current!),
    [order, selected?.name, stateName]
  )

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
    onSelect(inOrder[to].name)
  }

  return (
    <section
      ref={list}
      aria-label="Targets"
      onKeyDown={followKeys}
      className="min-w-0 flex-1 overflow-y-auto border-r px-2 pb-3 [scrollbar-color:var(--border)_transparent] [scrollbar-width:thin]"
    >
      {groups.map((group) => (
        <TargetGroup
          key={group.title}
          title={old ? group.oldTitle : group.title}
          targets={group.targets}
          lostFocus={lostFocus}
          {...props}
        />
      ))}
    </section>
  )
}

function rowsOf(list: HTMLElement) {
  return Array.from(list.querySelectorAll("button"))
}

function showFocus(list: HTMLElement) {
  const options = { block: "nearest", container: "nearest" } as const
  list.querySelector(":focus-visible")?.scrollIntoView(options)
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
  onSelect,
  lostFocus,
  old,
  when,
}: { target: Target } & RowProps) {
  const { name, health, result, status, duration_ms, probed_at } = target
  const isSelected = target === selected
  const id = useId()
  const button = useRef<HTMLButtonElement>(null)

  useLayoutEffect(() => {
    const row = button.current
    return () => {
      if (document.activeElement === row) {
        lostFocus.current = name
      }
    }
  }, [lostFocus, name])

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
        tabIndex={isSelected ? 0 : -1}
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
