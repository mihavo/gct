import type { Health, Target } from "@/targets"
import { searchFor } from "@/textSearch"

export type TargetFilter = { text: string; health?: Health }

export const noFilter: TargetFilter = { text: "", health: undefined }

export function createFilter({ text, health }: TargetFilter) {
  const hasText = searchFor(text)
  return (target: Target) =>
    (!health || target.health === health) && hasText(target.name)
}
