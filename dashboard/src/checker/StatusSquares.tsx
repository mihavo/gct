import { byName, notProbedYet } from "@/checker/groups"
import { HealthMark } from "@/components/icons"
import type { Health, Target } from "@/targets"

const mostColumns = 32

type StatusSquaresProps = {
  targets: Target[]
  selected?: Target
  filter?: Health
  old: boolean
  onPick: (name: string) => void
}

export function StatusSquares({
  targets,
  selected,
  filter,
  old,
  onPick,
}: StatusSquaresProps) {
  return (
    <div
      aria-hidden="true"
      className="grid shrink-0 auto-cols-[12px] grid-flow-col gap-[3px]"
      style={{ gridTemplateRows: `repeat(${rowsFor(targets.length)}, 12px)` }}
    >
      {targets.toSorted(byName).map((target) => {
        const { name, health } = target
        const outline =
          target === selected
            ? "outline-[1.5px] outline-foreground"
            : "outline-control hover:outline-[1.5px]"
        const faded = filter && health !== filter ? "opacity-[0.18]" : ""
        return (
          <button
            key={name}
            type="button"
            tabIndex={-1}
            title={`${name}, ${old ? `was ${health}` : health}`}
            onMouseDown={(event) => event.preventDefault()}
            onClick={() => onPick(name)}
            className={`flex items-center justify-center rounded-[2.5px] outline-offset-1 ${look(target, old)} ${outline} ${faded}`}
          >
            {!notProbedYet(target) && <HealthMark health={health} />}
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

function look(target: Target, old: boolean) {
  const { health, result } = target
  if (notProbedYet(target)) {
    return "border border-dashed border-control"
  }
  if (old) {
    return health === "healthy"
      ? "border"
      : "border border-control text-muted-foreground"
  }
  switch (health) {
    case "unhealthy":
      return "bg-destructive text-white"
    case "unknown":
      return "border border-unknown bg-unknown-soft text-unknown"
    case "healthy":
      return result === "OK"
        ? "bg-square"
        : "border border-square bg-square-soft"
  }
}
