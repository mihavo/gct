import { PageLink } from "@/components/PageLink"
import { whyClosed } from "@/pages"

const destinations = {
  checker: { label: "Show in Checker", parameter: "target" },
  tailer: { label: "Show in Tailer", parameter: "text" },
}

const look =
  "flex h-[30px] shrink-0 items-center gap-2 rounded-lg bg-secondary px-[11px] font-medium whitespace-nowrap"

export function ShowIn({
  page,
  name,
  setUp,
  closed = whyClosed(page, setUp),
}: {
  page: keyof typeof destinations
  name: string
  setUp: string[]
  closed?: string
}) {
  const { label, parameter } = destinations[page]
  if (closed) {
    return (
      <button
        type="button"
        disabled
        className={`${look} cursor-not-allowed text-muted-foreground`}
      >
        <span>{label}</span>{" "}
        <span className="text-[0.625rem]/[0.75rem] font-normal">{closed}</span>
      </button>
    )
  }
  return (
    <PageLink
      href={`/${page}?${new URLSearchParams({ [parameter]: name })}`}
      className={`${look} text-foreground hover:bg-accent`}
    >
      {label}
    </PageLink>
  )
}
