import type { ProjectedEdge } from '../../../lib/graph.types.ts'
import type { Point, Route, Size } from './layout-model.ts'

type Axis = keyof Point
type Segment = { axis: Axis; line: number; low: number; high: number }
export type Wire = Segment & { index: number }
type Score = [overlap: number, crossings: number, close: number]
type Box = Point & Size

export const LANE_GAP = 12
const gapRadius = 8
const tolerance = 0.0001
const opposite = { x: 'y', y: 'x' } as const
const emptyScore = (): Score => [0, 0, 0]
export const compareTraffic = (a: Score, b: Score) => a[0] - b[0] || a[1] - b[1] || a[2] - b[2]

const segment = (a: Point, b: Point): Segment => {
  const axis = a.x === b.x ? 'x' : 'y'
  const span = opposite[axis]
  return { axis, line: a[axis], low: Math.min(a[span], b[span]), high: Math.max(a[span], b[span]) }
}

const routeSegments = ({ points }: Route) =>
  points.slice(1).map((b, i) => segment(points[i], b)).filter(({ low, high }) => high > low)

const visitLines = (wires: Wire[], low: number, high: number, visit: (wire: Wire) => void) => {
  let start = 0, end = wires.length
  while (start < end) {
    const middle = (start + end) >>> 1
    if (wires[middle].line < low) start = middle + 1
    else end = middle
  }
  for (let i = start; i < wires.length && wires[i].line <= high; i++) visit(wires[i])
}

export function routeTraffic(routes: readonly (Route | null)[]) {
  const byRoute = new Map<number, Wire[]>()
  let lines: Record<Axis, Wire[]> | undefined
  const set = (index: number, route: Route) => {
    byRoute.set(index, routeSegments(route).map((part) => ({ ...part, index })))
    lines = undefined
  }
  routes.forEach((route, index) => { if (route) set(index, route) })

  const visit = (
    index: number, part: Segment, halfOpen: boolean, hit: (wire: Wire, score: Score) => void,
  ) => {
    if (part.high <= part.low) return
    if (!lines) {
      lines = { x: [], y: [] }
      for (const wires of byRoute.values())
        for (const wire of wires) lines[wire.axis].push(wire)
      for (const axis of ['x', 'y'] as const) lines[axis].sort((a, b) => a.line - b.line)
    }

    visitLines(lines[part.axis], part.line - LANE_GAP, part.line + LANE_GAP, (wire) => {
      if (wire.index === index) return
      const overlap = Math.min(part.high, wire.high) - Math.max(part.low, wire.low)
      if (overlap <= tolerance) return
      const distance = Math.abs(part.line - wire.line)
      if (distance < tolerance) hit(wire, [overlap, 0, 0])
      else if (distance < LANE_GAP) hit(wire, [0, 0, overlap * (1 - distance / LANE_GAP)])
    })
    visitLines(lines[opposite[part.axis]], part.low - tolerance, part.high + tolerance, (wire) => {
      if (wire.index === index || part.line < wire.low - tolerance || part.line > wire.high + tolerance) return
      if (halfOpen && wire.line >= part.high - tolerance) return
      const insidePart = wire.line > part.low + tolerance && wire.line < part.high - tolerance
      const insideWire = part.line > wire.low + tolerance && part.line < wire.high - tolerance
      if (insidePart || insideWire || halfOpen) hit(wire, [0, 1, 0])
    })
  }

  const score = (index: number, route: Route, nearby?: Set<Wire>) => {
    const result = emptyScore()
    for (const part of routeSegments(route))
      visit(index, part, false, (wire, [overlap, crossings, close]) => {
        result[0] += overlap
        result[1] += crossings
        result[2] += close
        nearby?.add(wire)
      })
    return result
  }

  const cost = (index: number, a: Point, b: Point) => {
    let total = 0
    visit(index, segment(a, b), true, (_, [overlap, crossings, close]) => {
      total += 64 * overlap + 2048 * crossings + 4 * close
    })
    return total
  }

  return { set, score, cost, visit, byRoute }
}

const priority = { triggers: 3, connects_to: 2, depends_on: 1 }
const room = (wire: Wire, along: number, clearance: number) =>
  along - wire.low >= clearance && wire.high - along >= clearance

export function crossingGaps(edges: readonly ProjectedEdge[], routes: readonly (Route | null)[]) {
  const gaps = new Map<number, Box[]>()
  const traffic = routeTraffic(routes)
  for (const [index, wires] of traffic.byRoute)
    for (const a of wires)
      traffic.visit(index, a, false, (b, [, crosses]) => {
        if (!crosses || b.index <= index || !room(a, b.line, 3) || !room(b, a.line, 3)) return
        const difference = priority[edges[a.index].kind] - priority[edges[b.index].kind]
        const preferred = (difference ? difference < 0 : a.axis === 'x') ? a : b
        const other = preferred === a ? b : a
        // Keep the whole gap away from bends, ports, and arrowheads.
        const under = room(preferred, other.line, 16) ? preferred
          : room(other, preferred.line, 16) ? other : undefined
        if (!under) return
        const x = a.axis === 'x' ? a.line : b.line
        const y = a.axis === 'y' ? a.line : b.line
        if (!gaps.has(under.index)) gaps.set(under.index, [])
        const boxes = gaps.get(under.index)!
        const left = x - gapRadius, top = y - gapRadius
        if (!boxes.some((box) => box.x === left && box.y === top)) {
          boxes.push({ x: left, y: top, width: 2 * gapRadius, height: 2 * gapRadius })
        }
      })
  return gaps
}

export const routeBoxes = (routes: readonly (Route | null)[]) =>
  routes.flatMap((route) => route ? routeSegments(route).map(({ axis, line, low, high }) => ({
    x: (axis === 'x' ? line : low) - 4,
    y: (axis === 'y' ? line : low) - 4,
    width: (axis === 'x' ? 0 : high - low) + 8,
    height: (axis === 'y' ? 0 : high - low) + 8,
  })) : [])
