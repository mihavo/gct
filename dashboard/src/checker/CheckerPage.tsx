import { summarize } from "@/checker/summary"
import { TargetList } from "@/checker/TargetList"
import { useTargets } from "@/checker/useTargets"
import { Badge } from "@/components/ui/badge"
import type { Target } from "@/targets"

export function CheckerPage() {
  const { targets, unreachable } = useTargets()

  return (
    <main className="my-2 mr-2 flex min-w-0 flex-1 flex-col overflow-hidden rounded-xl border bg-card shadow-xs dark:shadow-none">
      <header className="flex h-12 shrink-0 items-center gap-2.5 border-b px-4">
        <h1 className="text-[0.875rem]/[1.125rem] font-semibold">Checker</h1>
        {unreachable && (
          <Badge size="pill" render={<p role="alert" />}>
            Can't reach the checker
          </Badge>
        )}
        {!unreachable && !targets && (
          <Badge size="pill" render={<p />}>
            Loading targets
          </Badge>
        )}
        {targets && <Summary targets={targets} />}
      </header>
      {unreachable && (
        <p className="flex flex-1 items-center justify-center bg-quiet text-base font-semibold">
          No results to show
        </p>
      )}
      {targets && (
        <div className="flex min-h-0 flex-1">
          <TargetList targets={targets} />
          <div className="w-[400px] shrink-0 min-[1800px]:w-[480px]" />
        </div>
      )}
    </main>
  )
}

function Summary({ targets }: { targets: Target[] }) {
  const urgent = targets.some((target) => target.health === "unhealthy")
  return (
    <Badge
      size="pill"
      variant={urgent ? "destructive" : "secondary"}
      render={<p />}
    >
      {summarize(targets)}
    </Badge>
  )
}
