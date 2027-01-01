export function searchFor(text: string) {
  const searched = fold(text.trim())
  return (candidate: string) => fold(candidate).includes(searched)
}

function fold(text: string) {
  return text.toLowerCase().toUpperCase()
}
