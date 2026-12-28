import type { ReactNode } from "react"
import { ResultBadge } from "@/checker/ResultBadge"
import { formatDuration } from "@/checker/times"
import { HealthShape } from "@/components/icons"
import { Badge } from "@/components/ui/badge"
import type { Target } from "@/targets"

const mostBars = 8

type TargetDetailsProps = {
  target: Target
  threshold: number
  old: boolean
  when: (time: number) => string
}

export function TargetDetails({
  target,
  threshold,
  old,
  when,
}: TargetDetailsProps) {
  const { name, health, result, status, duration_ms, probed_at } = target
  const failed = target.failed_in_a_row
  return (
    <section aria-label="Selected target">
      <p className="min-h-14 px-[22px] pt-4 pb-3 text-xl/7 font-semibold tracking-[-0.015em] wrap-anywhere">
        {name}
      </p>
      <dl>
        <Detail label="Status">
          <Badge size="status" variant={old ? "old" : health}>
            <HealthShape health={health} old={old} />
            {old ? `was ${health}` : health}
          </Badge>
          <ResultBadge result={result} old={old} />
        </Detail>
        <Detail label="Failed in a row">
          <span
            className={`min-w-[104px] text-lg/[1.625rem] font-semibold tracking-[-0.01em] ${old ? "text-muted-foreground" : ""}`}
          >
            {failed < threshold ? `${failed} of ${threshold}` : failed}
          </span>
          <FailedBars failed={failed} threshold={threshold} old={old} />
        </Detail>
      </dl>
      <dl className="grid grid-cols-3 border-y bg-quiet px-[22px] py-3.5">
        <Fact label="Received">{status ?? "none"}</Fact>
        <Fact label="Duration">{formatDuration(duration_ms)}</Fact>
        <Fact label={old ? "Probed at" : "Age"}>
          {probed_at === undefined ? "-" : when(Date.parse(probed_at))}
        </Fact>
      </dl>
      <div className="px-[22px] py-3.5">
        <button
          type="button"
          disabled
          className="flex h-[30px] cursor-not-allowed items-center gap-2 rounded-lg bg-secondary px-[11px] font-medium text-muted-foreground"
        >
          <span>Show in Tailer</span>
          <span className="text-[0.625rem]/[0.75rem] font-normal">Soon</span>
        </button>
      </div>
    </section>
  )
}

function Detail({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="flex min-h-[92px] flex-col justify-center gap-[9px] border-t px-[22px] py-3.5">
      <dt className="text-muted-foreground">{label}</dt>
      <dd className="flex min-h-[26px] items-center gap-3.5">{children}</dd>
    </div>
  )
}

function Fact({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div>
      <dt className="text-xs text-muted-foreground">{label}</dt>
      <dd className="mt-0.5 font-medium">{children}</dd>
    </div>
  )
}

type FailedBarsProps = { failed: number; threshold: number; old: boolean }

function FailedBars({ failed, threshold, old }: FailedBarsProps) {
  const filled = old ? "bg-control" : "bg-destructive"
  return (
    <span
      aria-hidden="true"
      className="flex h-1.5 w-[76px] shrink-0 gap-1 *:rounded-full"
    >
      {threshold > mostBars ? (
        <span className="flex-1 overflow-hidden bg-border">
          <span
            className={`block h-full rounded-full ${filled}`}
            style={{ width: shareOf(failed, threshold) }}
          />
        </span>
      ) : (
        Array.from({ length: threshold }, (_, index) => (
          <span
            key={index}
            className={`flex-1 ${index < failed ? filled : "bg-border"}`}
          />
        ))
      )}
    </span>
  )
}

function shareOf(failed: number, threshold: number) {
  if (failed === 0) {
    return 0
  }
  return failed < threshold
    ? `clamp(6px, ${(failed / threshold) * 100}%, 100% - 6px)`
    : "100%"
}
