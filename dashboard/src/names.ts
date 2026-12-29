export type Named = { name: string }

const collator = new Intl.Collator("en", { numeric: true })

export function byName(a: Named, b: Named) {
  return collator.compare(a.name, b.name)
}
