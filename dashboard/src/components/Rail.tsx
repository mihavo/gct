import { PageLink } from "@/components/PageLink"
import { ThemeSwitch } from "@/components/ThemeSwitch"
import { pages, whyClosed, type Page } from "@/pages"

type RailProps = { current: Page; setUp: string[] }

export function Rail({ current, setUp }: RailProps) {
  return (
    <div className="flex w-[60px] shrink-0 flex-col items-center gap-2.5 px-1.5 pt-3.5 pb-2">
      <span className="font-semibold tracking-[-0.01em]">gct</span>
      <nav aria-label="Pages" className="flex w-full flex-col gap-0.5">
        {pages.map((page) => (
          <RailItem
            key={page.id}
            page={page}
            isCurrent={page === current}
            closed={whyClosed(page.id, setUp)}
          />
        ))}
      </nav>
      <ThemeSwitch />
    </div>
  )
}

function RailItem({
  page: { id, name, Icon },
  isCurrent,
  closed,
}: {
  page: Page
  isCurrent: boolean
  closed?: string
}) {
  const look = `flex w-full flex-col items-center justify-center gap-[3px] rounded-lg text-[0.6875rem]/[0.875rem] ${isCurrent ? "bg-card font-medium shadow-xs ring ring-border dark:shadow-none" : "text-muted-foreground"}`
  const current = isCurrent ? "page" : undefined
  if (closed) {
    return (
      <button
        type="button"
        disabled
        aria-current={current}
        className={`${look} h-[58px] cursor-not-allowed`}
      >
        <Icon />
        <span>{name}</span>
        <span className="text-[0.625rem]/[0.75rem] font-normal tracking-tight whitespace-nowrap">
          {closed}
        </span>
      </button>
    )
  }
  return (
    <PageLink
      href={`/${id}`}
      aria-current={current}
      className={`${look} h-[46px] ${isCurrent ? "" : "hover:text-foreground"}`}
    >
      <Icon />
      {name}
    </PageLink>
  )
}
