import type { ReactNode } from "react"
import { ClockIcon } from "@/components/icons"

export function BannerStrip({ children }: { children: ReactNode }) {
  return (
    <div
      role="alert"
      className="flex h-9 shrink-0 items-center gap-2.5 bg-foreground px-4 text-card"
    >
      <ClockIcon />
      {children}
    </div>
  )
}
