import type { ReactNode } from "react"
import { CheckerIcon, GateIcon, TailerIcon } from "@/components/icons"

const item =
  "flex w-full flex-col items-center justify-center gap-[3px] rounded-lg text-[0.6875rem]/[0.875rem]"

export function Rail() {
  return (
    <div className="flex w-[60px] shrink-0 flex-col items-center gap-2.5 px-1.5 pt-3.5">
      <span className="font-semibold tracking-[-0.01em]">gct</span>
      <nav aria-label="Pages" className="flex w-full flex-col gap-0.5">
        <a
          href="/"
          aria-current="page"
          className={`${item} h-[46px] bg-card font-medium shadow-xs ring ring-border dark:shadow-none`}
        >
          <CheckerIcon />
          Checker
        </a>
        <PlannedPage icon={<GateIcon />} name="Gate" />
        <PlannedPage icon={<TailerIcon />} name="Tailer" />
      </nav>
    </div>
  )
}

function PlannedPage({ icon, name }: { icon: ReactNode; name: string }) {
  return (
    <button
      type="button"
      disabled
      className={`${item} h-[58px] cursor-not-allowed text-muted-foreground`}
    >
      {icon}
      <span>{name}</span>
      <span className="text-[0.625rem]/[0.75rem]">Soon</span>
    </button>
  )
}
