import type { Health, Target } from "@/targets"
import { byName } from "@/names"
import type { History, HistoryAnswer } from "@/history"
import type { Known } from "@/useAnswers"

export type HistoryState =
  | { name: "loading" | "not available" | "failed" }
  | { name: "shown"; history: History; failed: boolean; old: boolean }

export function afterHiding(
  known: Known<HistoryAnswer>
): Known<HistoryAnswer> {
  return known.contact === "answered" ? { ...known, contact: "waiting" } : known
}

export function historyState({
  contact,
  received,
}: Known<HistoryAnswer>): HistoryState {
  if (received?.answer.available) {
    return {
      name: "shown",
      history: received.answer,
      failed: contact === "failed",
      old: contact !== "answered",
    }
  }
  if (contact === "failed") {
    return { name: "failed" }
  }
  return { name: received ? "not available" : "loading" }
}

export function healthsOf(targets?: Target[]) {
  const healths = targets
    ?.toSorted(byName)
    .map(({ name, health }): [string, Health] => [name, health])
  return healths && JSON.stringify(healths)
}
