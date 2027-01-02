import type { ReactNode } from "react"

export function Segments({
  label,
  className = "",
  children,
}: {
  label: string
  className?: string
  children: ReactNode
}) {
  return (
    <div
      role="group"
      aria-label={label}
      className={`flex gap-0.5 rounded-lg bg-secondary p-0.5 ${className}`}
    >
      {children}
    </div>
  )
}

export function Segment({
  label,
  active,
  onClick,
  children,
}: {
  label?: string
  active: boolean
  onClick: () => void
  children: ReactNode
}) {
  return (
    <button
      type="button"
      aria-label={label}
      aria-pressed={active}
      onClick={onClick}
      className={`flex h-6 items-center gap-[5px] rounded-md px-[9px] text-xs whitespace-nowrap ${active ? "bg-active font-medium shadow-xs ring ring-border dark:shadow-none dark:ring-0" : "text-muted-foreground hover:text-foreground"}`}
    >
      {children}
    </button>
  )
}
