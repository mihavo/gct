type Keys = Pick<KeyboardEvent, "altKey" | "ctrlKey" | "metaKey" | "shiftKey">

export function hasModifier({ altKey, ctrlKey, metaKey, shiftKey }: Keys) {
  return altKey || ctrlKey || metaKey || shiftKey
}
