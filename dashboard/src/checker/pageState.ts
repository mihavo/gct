import type { Answer, Target } from "@/targets"

export type Received = { answer: Answer; at: number }

export type Known = {
  contact: "waiting" | "answered" | "failed"
  received?: Received
}

export type StateWithRows = { received: Received } & (
  | { name: "current"; old: false; latest: number }
  | { name: "stale"; old: true; latest: number }
  | { name: "unreachable with rows"; old: true; latest?: number }
  | { name: "back and waiting"; old: true; latest?: number }
  | { name: "no results yet"; old: false; latest?: undefined }
  | { name: "no results arriving"; old: false; latest?: undefined }
)

export type PageState = { name: "loading" | "unreachable" } | StateWithRows

export function afterAnswer(received: Received): Known {
  return { contact: "answered", received }
}

export function afterFailure({ received }: Known): Known {
  return { contact: "failed", received }
}

export function afterHiding(known: Known): Known {
  const looksCurrent =
    known.contact === "answered" && !known.received?.answer.stale
  return looksCurrent ? { ...known, contact: "waiting" } : known
}

export function pageState({ contact, received }: Known): PageState {
  if (!received || (contact !== "answered" && !hasRows(received))) {
    return { name: contact === "failed" ? "unreachable" : "loading" }
  }

  const { stale, targets } = received.answer
  const latest = latestProbe(targets)

  if (contact === "failed") {
    return { name: "unreachable with rows", old: true, received, latest }
  }
  if (contact === "waiting") {
    return { name: "back and waiting", old: true, received, latest }
  }
  if (latest === undefined) {
    return {
      name: stale ? "no results arriving" : "no results yet",
      old: false,
      received,
    }
  }
  return stale
    ? { name: "stale", old: true, received, latest }
    : { name: "current", old: false, received, latest }
}

function hasRows({ answer }: Received) {
  return answer.targets.length > 0
}

function latestProbe(targets: Target[]) {
  const times = targets.flatMap(({ probed_at }) =>
    probed_at === undefined ? [] : [Date.parse(probed_at)]
  )
  return times.length === 0 ? undefined : Math.max(...times)
}
