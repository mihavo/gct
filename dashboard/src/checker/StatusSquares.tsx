import { notProbedYet } from "@/checker/groups"
import { HealthMark } from "@/components/icons"
import { Squares } from "@/components/Squares"
import { byName } from "@/names"
import type { Health, Target } from "@/targets"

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
    <Squares
      items={targets.toSorted(byName)}
      selected={selected}
      describe={({ name, health }) =>
        `${name}, ${old ? `was ${health}` : health}`
      }
      look={(target) => look(target, old)}
      mark={(target) =>
        !notProbedYet(target) && <HealthMark health={target.health} />
      }
      isFaded={({ health }) => filter !== undefined && health !== filter}
      onPick={onPick}
    />
  )
}

function look(target: Target, old: boolean) {
  const { health, result } = target
  if (notProbedYet(target)) {
    return "border border-dashed border-control"
  }
  if (old) {
    return "border border-control text-muted-foreground"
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
