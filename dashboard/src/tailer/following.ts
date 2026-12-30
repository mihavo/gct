const endPx = 4

export type Place = { top: number; height: number; length: number }

export function decideFollowing(
  wasFollowing: boolean,
  topBefore: number,
  { top, height, length }: Place
) {
  if (height === 0 || (top === topBefore && length > height)) {
    return wasFollowing
  }
  const isAtEnd = length - top - height <= endPx
  return isAtEnd || (wasFollowing && top > topBefore)
}
