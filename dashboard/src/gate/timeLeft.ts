import type { Answer, Route } from "@/gate/routes"
import type { Received } from "@/useAnswers"

export function timeLeft(
  { handling, reason, breaker, settings }: Route,
  { answer, at }: Received<Answer>,
  now: number
) {
  if (breaker.state !== "open" || handling === "ready_to_test") {
    return undefined
  }
  const leftInAnswer =
    Date.parse(breaker.opened_at) +
    settings.breaker_open_ms -
    Date.parse(answer.now)
  const wasOver =
    leftInAnswer < 0 || (leftInAnswer === 0 && reason === "unhealthy")
  return wasOver ? undefined : leftInAnswer - Math.max(0, now - at)
}
