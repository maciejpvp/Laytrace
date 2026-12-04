import type { Point, Route, Size } from './layout-model.ts'

type Box = Point & Size
type Endpoint = { id: string; parent: Endpoint | null }

export type GroupCover = {
  id: string
  bounds: Box
  opacity?: number
  clipPath?: string
}

export type EdgeCover = { bounds: Box; groups: GroupCover[] }

// Include corner curves, stroke decorations, and the arrowhead.
const paintPadding = 16

export function routePaintBounds({ points }: Route): Box {
  let left = Infinity, top = Infinity, right = -Infinity, bottom = -Infinity
  for (const { x, y } of points) {
    left = Math.min(left, x)
    top = Math.min(top, y)
    right = Math.max(right, x)
    bottom = Math.max(bottom, y)
  }
  return {
    x: left - paintPadding, y: top - paintPadding,
    width: right - left + 2 * paintPadding, height: bottom - top + 2 * paintPadding,
  }
}

const intersects = (box: Box, left: number, top: number, right: number, bottom: number) =>
  right >= box.x && left <= box.x + box.width && bottom >= box.y && top <= box.y + box.height

export function edgeCover(
  route: Route, from: Endpoint, to: Endpoint, groups: readonly GroupCover[],
): EdgeCover | undefined {
  if (!groups.length || route.points.length < 2) return

  const connected = new Set<string>()
  for (const endpoint of [from, to]) {
    for (let item: Endpoint | null = endpoint; item; item = item.parent) connected.add(item.id)
  }
  const unrelated = groups.filter(({ id, opacity }) => opacity !== 0 && !connected.has(id))
  if (!unrelated.length) return

  const segments = route.points.slice(1).map((point, index) => {
    const previous = route.points[index]
    return {
      left: Math.min(previous.x, point.x) - paintPadding,
      top: Math.min(previous.y, point.y) - paintPadding,
      right: Math.max(previous.x, point.x) + paintPadding,
      bottom: Math.max(previous.y, point.y) + paintPadding,
    }
  })
  const crossed = unrelated.filter(({ bounds }) =>
    segments.some(({ left, top, right, bottom }) => intersects(bounds, left, top, right, bottom)))
  if (!crossed.length) return

  return { bounds: routePaintBounds(route), groups: crossed }
}
