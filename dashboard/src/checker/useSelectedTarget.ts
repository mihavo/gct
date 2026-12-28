import { useState } from "react"
import { groupTargets } from "@/checker/groups"
import type { Target } from "@/targets"

export function useSelectedTarget(targets: Target[]) {
  const [name, select] = useState<string>()
  const selected =
    targets.find((target) => target.name === name) ??
    groupTargets(targets)[0]?.targets[0]
  if (selected?.name !== name) {
    select(selected?.name)
  }
  return [selected, select] as const
}
