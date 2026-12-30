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
