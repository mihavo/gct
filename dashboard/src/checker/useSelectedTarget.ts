import { useState } from "react"
import { groupTargets } from "@/checker/groups"
import type { Received } from "@/checker/pageState"

type Choice = {
  opened: URLSearchParams
  name?: string
  linkedAfter?: { received?: Received }
}

export function useSelectedTarget(
  opened: URLSearchParams,
  received?: Received
) {
  const [choice, setChoice] = useState(() => openWith(opened, received))
  const targets = received?.answer.targets ?? []
  let next = choice.opened === opened ? choice : openWith(opened, received, choice)
  const named = targets.find(({ name }) => name === next.name)
  const selected = named ?? groupTargets(targets)[0]?.targets[0]
  const waiting =
    !named && next.linkedAfter && next.linkedAfter.received === received
  if (!waiting && (next.linkedAfter || next.name !== selected?.name)) {
    next = { opened, name: selected?.name }
  }
  if (next !== choice) {
    setChoice(next)
  }
  return [selected, (name: string) => setChoice({ opened, name })] as const
}

function openWith(
  opened: URLSearchParams,
  received?: Received,
  before?: Choice
): Choice {
  const linked = opened.get("target")
  return linked === null
    ? { ...before, opened }
    : { opened, name: linked, linkedAfter: { received } }
}
