import { memo, type Ref } from "react"

type SearchFieldProps = {
  ref?: Ref<HTMLInputElement>
  label: string
  text: string
  onChange: (text: string) => void
  className: string
}

export const SearchField = memo(function SearchField({
  ref,
  label,
  text,
  onChange,
  className,
}: SearchFieldProps) {
  return (
    <input
      ref={ref}
      type="search"
      aria-label={label}
      placeholder={label}
      autoComplete="off"
      spellCheck={false}
      value={text}
      onChange={(event) => onChange(event.target.value)}
      className={`h-[30px] rounded-lg bg-secondary px-2.5 placeholder:text-muted-foreground ${className}`}
    />
  )
})
