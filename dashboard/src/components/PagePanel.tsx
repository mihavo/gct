import type { ReactNode } from "react"

export function PagePanel({
  name,
  header,
  children,
}: {
  name: string
  header: ReactNode
  children: ReactNode
}) {
  return (
    <main className="my-2 mr-2 flex min-w-0 flex-1 flex-col overflow-hidden rounded-xl border bg-card shadow-xs dark:shadow-none">
      <header className="flex h-12 shrink-0 items-center gap-2.5 border-b pr-2.5 pl-4">
        <h1 className="text-[0.875rem]/[1.125rem] font-semibold">{name}</h1>
        {header}
      </header>
      {children}
    </main>
  )
}

export function NothingToShow({ children }: { children: ReactNode }) {
  return (
    <p className="flex flex-1 items-center justify-center bg-quiet text-base font-semibold">
      {children}
    </p>
  )
}
