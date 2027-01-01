export function LostIcon() {
  return (
    <svg
      viewBox="0 0 16 16"
      className="size-4 shrink-0 fill-none stroke-current stroke-[1.4]"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      <path d="M9.5 4.5l1-1a2.5 2.5 0 0 1 3.5 3.5l-2 2M6.5 11.5l-1 1A2.5 2.5 0 0 1 2 9l2-2" />
      <path d="M2.5 2.5l11 11" />
    </svg>
  )
}

export function DownIcon() {
  return (
    <svg
      viewBox="0 0 16 16"
      className="size-3.5 shrink-0 fill-none stroke-current stroke-[1.6]"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      <path d="M8 3v10M4 9l4 4 4-4" />
    </svg>
  )
}

export function OpenIcon({ isOpen }: { isOpen: boolean }) {
  return (
    <svg
      viewBox="0 0 16 16"
      className="size-3.5 shrink-0 fill-none stroke-current stroke-[1.6]"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      <path d={isOpen ? "M4 6l4 4 4-4" : "M6 4l4 4-4 4"} />
    </svg>
  )
}

export function EyeIcon({ isOpen }: { isOpen: boolean }) {
  return (
    <svg
      viewBox="0 0 16 16"
      className={`size-3.5 shrink-0 fill-none stroke-current stroke-[1.6] ${isOpen ? "" : "text-muted-foreground"}`}
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      {isOpen ? (
        <>
          <path d="M2 8s2.4-4.3 6-4.3S14 8 14 8s-2.4 4.3-6 4.3S2 8 2 8z" />
          <circle cx="8" cy="8" r="1.8" />
        </>
      ) : (
        <path d="M2 2l12 12M6.5 3.9A7 7 0 0 1 8 3.7c3.6 0 6 4.3 6 4.3a10 10 0 0 1-1.7 2.1M9.6 11.9a6 6 0 0 1-1.6.4C4.4 12.3 2 8 2 8a10 10 0 0 1 2.3-2.7" />
      )}
    </svg>
  )
}

export function CheckIcon() {
  return (
    <svg
      viewBox="0 0 16 16"
      className="size-3.5 shrink-0 fill-none stroke-current stroke-[2.2]"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      <path d="M3.5 8.3l3 3 6-6.6" />
    </svg>
  )
}
