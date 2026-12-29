const utcTime = /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d+)?Z$/

export async function fetchAnswer<Answer>(
  address: string,
  isAnswer: (value: unknown) => value is Answer,
  signal: AbortSignal
): Promise<Answer> {
  const response = await fetch(address, { signal, cache: "no-store" })
  if (!response.ok) {
    throw new Error(`the dashboard server answered ${response.status}`)
  }
  const answer: unknown = await response.json()
  if (!isAnswer(answer)) {
    throw new Error("the answer isn't valid")
  }
  return answer
}

export function isObject(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null
}

export function isTime(value: unknown) {
  return (
    typeof value === "string" &&
    utcTime.test(value) &&
    !Number.isNaN(Date.parse(value))
  )
}
