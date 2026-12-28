export type Health = "healthy" | "unhealthy" | "unknown"

export type Target = {
  name: string
  health: Health
  result: string
  status?: number
  duration_ms?: number
}

export async function fetchTargets(signal: AbortSignal): Promise<Target[]> {
  const response = await fetch("/api/targets", { signal })
  if (!response.ok) {
    throw new Error(`the dashboard server answered ${response.status}`)
  }
  const answer = await response.json()
  if (!Array.isArray(answer?.targets)) {
    throw new Error("the answer has no targets")
  }
  return answer.targets
}
