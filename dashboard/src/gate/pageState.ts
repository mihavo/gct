import type { Answer } from "@/gate/routes"
import type * as answers from "@/useAnswers"

type Known = answers.Known<Answer>

export type StateWithRows = { received: answers.Received<Answer> } & (
  | { name: "current"; old: false }
  | { name: "back and waiting" | "unreachable with rows"; old: true }
)

export type PageState =
  | { name: "loading" }
  | { name: "unreachable"; received?: answers.Received<Answer> }
  | StateWithRows

export function afterHiding(known: Known): Known {
  return known.contact === "answered" ? { ...known, contact: "waiting" } : known
}

export function pageState({ contact, received }: Known): PageState {
  if (received && contact === "answered") {
    return { name: "current", old: false, received }
  }
  const failed = contact === "failed"
  if (!received || received.answer.routes.length === 0) {
    return failed ? { name: "unreachable", received } : { name: "loading" }
  }
  return {
    name: failed ? "unreachable with rows" : "back and waiting",
    old: true,
    received,
  }
}
