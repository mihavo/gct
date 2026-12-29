import { useState } from "react"
import type { Named } from "@/names"
import type { Received } from "@/useAnswers"

type Choice = {
  opened: URLSearchParams
  name?: string
  linkedAfter?: { received?: Received<unknown> }
}

type SelectionProps<Item> = {
  opened: URLSearchParams
  parameter: string
  received?: Received<unknown>
  items: Item[]
  first?: Item
}

export function useSelection<Item extends Named>({
  opened,
  parameter,
  received,
  items,
  first,
}: SelectionProps<Item>) {
  const [choice, setChoice] = useState(() => openWith())
  let next = choice.opened === opened ? choice : openWith(choice)
  const named = items.find(({ name }) => name === next.name)
  const selected = named ?? first
  const waiting =
    !named && next.linkedAfter && next.linkedAfter.received === received
  if (!waiting && (next.linkedAfter || next.name !== selected?.name)) {
    next = { opened, name: selected?.name }
  }
  if (next !== choice) {
    setChoice(next)
  }
  return [selected, (name: string) => setChoice({ opened, name })] as const

  function openWith(before?: Choice): Choice {
    const linked = opened.get(parameter)
    return linked
      ? { opened, name: linked, linkedAfter: { received } }
      : { ...before, opened }
  }
}
