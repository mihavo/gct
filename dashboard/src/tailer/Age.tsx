import type { Clock } from "@/tailer/pageState"
import { formatAge, useNow } from "@/tailer/times"

export function Age({ time, clock }: { time: number; clock: Clock }) {
  const now = useNow()
  const sinceClock = Math.max(0, now - clock.at)
  return formatAge(clock.now + sinceClock - time)
}
