export function formatLength(milliseconds: number) {
  if (milliseconds < 1000) {
    return `${milliseconds}ms`
  }
  const parts = [
    [Math.floor(milliseconds / 3_600_000), "h"],
    [Math.floor(milliseconds / 60_000) % 60, "m"],
    [(milliseconds % 60_000) / 1000, "s"],
  ] as const
  return parts
    .filter(([amount]) => amount > 0)
    .map(([amount, unit]) => `${amount}${unit}`)
    .join(" ")
}
