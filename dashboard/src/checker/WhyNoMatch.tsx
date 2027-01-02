import type { TargetFilter } from "@/checker/targetFilter"

export function WhyNoMatch({
  text,
  health,
  old,
}: TargetFilter & { old: boolean }) {
  const searched = text.trim()
  if (!searched) {
    return old ? `No targets were ${health}` : `No ${health} targets`
  }
  const quoted = (
    <>
      "<bdi>{searched}</bdi>"
    </>
  )
  return (
    <span className="wrap-anywhere">
      {health && old ? (
        <>
          No targets matching {quoted} were {health}
        </>
      ) : (
        <>
          No {health && `${health} `}targets match {quoted}
        </>
      )}
    </span>
  )
}
