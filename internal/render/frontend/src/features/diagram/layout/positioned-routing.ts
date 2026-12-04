import type { GraphView } from '../../../lib/graph.types.ts'
import type { Layout, Point, Route, Size } from './layout-model.ts'
import type { Wire } from './route-traffic.ts'
import { GROUP_HEADER_HEIGHT } from './dimensions.ts'
import { compareTraffic, LANE_GAP, routeTraffic } from './route-traffic.ts'

type Box = Point & Size
type Obstacle = Box & { id: string }
type Axis = keyof Point
type Port = { point: Point; stub: Point; dx: number; dy: number; axis: number }
type SearchEntry = { state: number; cost: number; score: number }
type SegmentCost = (a: Point, b: Point) => number

const ROUTE_GAP = 8,
  PORT_LENGTH = 10,
  PORT_SPACING = 16,
  PORT_INSET = 12,
  BEND_COST = 24
function crosses(a: Point, b: Point, box: Box) {
  if (a.y === b.y)
    return (
      a.y > box.y &&
      a.y < box.y + box.height &&
      Math.max(a.x, b.x) > box.x &&
      Math.min(a.x, b.x) < box.x + box.width
    )
  return (
    a.x > box.x &&
    a.x < box.x + box.width &&
    Math.max(a.y, b.y) > box.y &&
    Math.min(a.y, b.y) < box.y + box.height
  )
}
function inside(point: Point, box: Box) {
  return point.x > box.x && point.x < box.x + box.width && point.y > box.y && point.y < box.y + box.height
}
function routingGroups(view: GraphView, id: string) {
  const item = view.items.get(id)!,
    result = item.expanded ? [id] : []
  for (let parent = item.parent; parent; parent = parent.parent) result.push(parent.id)
  return result
}
function obstacleGeometry(view: GraphView, layout: Layout) {
  return [...view.items.values()].map((item) => {
    const { x, y, width, height } = layout.positions.get(item.id)!
    const box = {
      id: item.id,
      x: x - ROUTE_GAP,
      y: y - ROUTE_GAP,
      width: width + ROUTE_GAP * 2,
      height: height + ROUTE_GAP * 2,
    }
    const header = item.expanded ? { ...box, height: GROUP_HEADER_HEIGHT + ROUTE_GAP * 2 } : box
    return { box, header, parent: item.parent?.id }
  })
}
function routingObstacles(geometry: ReturnType<typeof obstacleGeometry>, groups: string[]) {
  const allowed = new Set(groups),
    boxes: Obstacle[] = []
  for (const { box, header, parent } of geometry) {
    // The allowed set already includes every ancestor of an allowed parent.
    if (parent !== undefined && !allowed.has(parent)) continue
    boxes.push(allowed.has(box.id) ? header : box)
  }
  const lines = { x: new Map<number, Obstacle[]>(), y: new Map<number, Obstacle[]>() }
  const axes: Partial<Record<Axis, number[]>> = {}
  function crossesSegment(p: Point, q: Point) {
    const axis = p.y === q.y ? 'y' : 'x',
      span = axis === 'x' ? 'width' : 'height'
    const coordinate = p[axis],
      cache = lines[axis]
    if (!cache.has(coordinate)) {
      cache.set(
        coordinate,
        boxes.filter((box) => coordinate > box[axis] && coordinate < box[axis] + box[span]),
      )
    }
    return cache.get(coordinate)!.some((box) => crosses(p, q, box))
  }
  function coordinates(axis: Axis) {
    if (!axes[axis]) {
      const span = axis === 'x' ? 'width' : 'height'
      const values = [...new Set(boxes.flatMap((box) => [box[axis], box[axis] + box[span]]))].sort(
        (a, b) => a - b,
      )
      axes[axis] = [values[0] - 16, ...values, values.at(-1)! + 16]
    }
    return axes[axis]
  }
  return { boxes, crossesSegment, coordinates }
}
const portKey = (point: Point) => `${point.x},${point.y}`
function portsFor(
  view: GraphView,
  layout: Layout,
  id: string,
  obstacles: Obstacle[],
  occupied: ReadonlyMap<string, number>,
  degree: number,
) {
  const box = layout.positions.get(id)!,
    height = view.items.get(id)!.expanded ? GROUP_HEADER_HEIGHT : box.height
  const sides = [
    { point: { x: box.x + box.width, y: box.y + height / 2 }, dx: 1, dy: 0, axis: 0 },
    { point: { x: box.x, y: box.y + height / 2 }, dx: -1, dy: 0, axis: 0 },
    { point: { x: box.x + box.width / 2, y: box.y + height }, dx: 0, dy: 1, axis: 1 },
    { point: { x: box.x + box.width / 2, y: box.y }, dx: 0, dy: -1, axis: 1 },
  ]
  return sides.map(function* ({ point: center, dx, dy, axis }): Generator<Port, undefined> {
    const range = Math.max(0, (axis === 0 ? height : box.width) / 2 - PORT_INSET)
    const steps = range > 0 ? Math.max(Math.floor(range / PORT_SPACING), Math.ceil((degree - 1) / 2)) : 0
    const spacing = steps > 0 ? Math.min(PORT_SPACING, range / steps) : 0
    for (let slot = 0; slot <= steps * 2; slot++) {
      const offset = Math.ceil(slot / 2) * spacing * (slot % 2 ? 1 : -1)
      const point = { x: center.x + Math.abs(dy) * offset, y: center.y + Math.abs(dx) * offset }
      const stub = { x: point.x + dx * PORT_LENGTH, y: point.y + dy * PORT_LENGTH }
      if (
        occupied.has(portKey(point)) ||
        obstacles.some((b) => inside(stub, b) || (b.id !== id && crosses(point, stub, b)))
      )
        continue
      yield { point, stub, dx, dy, axis }
    }
  })
}
// A small priority queue keeps route searches responsive when infrastructure is expanded.
class RouteQueue {
  values: SearchEntry[] = []
  push(value: SearchEntry) {
    const a = this.values
    let i = a.length
    a.push(value)
    while (i) {
      const parent = (i - 1) >> 1
      if (a[parent].score <= value.score) break
      a[i] = a[parent]
      i = parent
    }
    a[i] = value
  }
  pop() {
    const a = this.values,
      first = a[0],
      last = a.pop()!
    if (a.length) {
      let i = 0
      while (i * 2 + 1 < a.length) {
        let child = i * 2 + 1
        if (child + 1 < a.length && a[child + 1].score < a[child].score) child++
        if (a[child].score >= last.score) break
        a[i] = a[child]
        i = child
      }
      a[i] = last
    }
    return first
  }
}
export function simplifyRoute(points: Point[]) {
  const result: Point[] = []
  for (const p of points) {
    const last = result.at(-1),
      before = result.at(-2)
    if (last && last.x === p.x && last.y === p.y) continue
    if (
      before &&
      last &&
      ((before.x === last.x && last.x === p.x) || (before.y === last.y && last.y === p.y))
    )
      result.pop()
    result.push(p)
  }
  return result
}
function svgRoute(points: Point[]): Route {
  return {
    points,
    d: points
      .map((p, i) => (i === 0 ? `M${p.x} ${p.y}` : p.x === points[i - 1].x ? `V${p.y}` : `H${p.x}`))
      .join(' '),
  }
}
function straightRoute(obstacles: Obstacle[], starts: Port[], goals: Port[], trafficCost?: SegmentCost) {
  let lowerBound = Infinity
  const straight = []
  for (const start of starts)
    for (const goal of goals) {
      const dx = goal.stub.x - start.stub.x,
        dy = goal.stub.y - start.stub.y
      const distance = Math.abs(dx) + Math.abs(dy)
      lowerBound = Math.min(lowerBound, distance)
      if (start.dx !== -goal.dx || start.dy !== -goal.dy) continue
      if ((start.dx && dy !== 0) || (start.dy && dx !== 0) || dx * start.dx + dy * start.dy < 0) continue
      straight.push({ start, goal, distance })
    }
  for (const { start, goal, distance } of straight) {
    if (
      distance === lowerBound &&
      !trafficCost?.(start.point, goal.point) &&
      !obstacles.some((box) => crosses(start.stub, goal.stub, box))
    ) {
      return svgRoute([start.point, goal.point])
    }
  }
  return null
}
function routeEdge(
  obstacles: ReturnType<typeof routingObstacles>,
  starts: Port[],
  goals: Port[],
  trafficCost: SegmentCost,
  tracks?: Record<Axis, number[]>,
) {
  if (!starts.length || !goals.length) return null
  const coordinates = (axis: Axis) =>
    [
      ...new Set([
        ...obstacles.coordinates(axis),
        ...starts.map((port) => port.stub[axis]),
        ...goals.map((port) => port.stub[axis]),
        ...(tracks?.[axis] ?? []),
      ]),
    ].sort((a, b) => a - b)
  const xs = coordinates('x'),
    ys = coordinates('y'),
    width = xs.length
  const index = (p: Point) => ys.indexOf(p.y) * width + xs.indexOf(p.x),
    point = (i: number) => ({ x: xs[i % width], y: ys[Math.floor(i / width)] })
  const goalAt = new Map(goals.map((p) => [index(p.stub), p])),
    size = xs.length * ys.length * 2
  // shortcut: bound optional reroutes on dense graphs, keep the current path when the search runs out.
  if (tracks && size > 200_000) return null
  const distance = new Float64Array(size).fill(Infinity),
    parent = new Int32Array(size).fill(-1),
    roots = new Map<number, Port>(),
    queue = new RouteQueue(),
    visibility = new Map<number, number>()
  function heuristic(p: Point) {
    let min = Infinity
    for (const { stub } of goals) min = Math.min(min, Math.abs(p.x - stub.x) + Math.abs(p.y - stub.y))
    return min + PORT_LENGTH
  }
  for (const port of starts) {
    const state = index(port.stub) * 2 + port.axis
    const cost = PORT_LENGTH + (trafficCost?.(port.point, port.stub) ?? 0)
    distance[state] = cost
    roots.set(state, port)
    queue.push({ state, cost, score: cost + heuristic(port.stub) })
  }
  let best = null,
    bestCost = Infinity
  let expanded = 0
  while (queue.values.length) {
    const entry = queue.pop()
    if (entry.score >= bestCost) break
    if (entry.cost !== distance[entry.state]) continue
    if (tracks && expanded++ === 1200) break
    const state = entry.state,
      i = state >> 1,
      axis = state % 2,
      p = point(i),
      goal = goalAt.get(i)
    if (goal) {
      const cost =
        entry.cost +
        PORT_LENGTH +
        (axis === goal.axis ? 0 : BEND_COST) +
        (trafficCost?.(goal.stub, goal.point) ?? 0)
      if (cost < bestCost) {
        best = { state, goal }
        bestCost = cost
      }
    }
    const col = i % width,
      row = Math.floor(i / width)
    for (const next of [
      col > 0 ? i - 1 : -1,
      col + 1 < width ? i + 1 : -1,
      row > 0 ? i - width : -1,
      row + 1 < ys.length ? i + width : -1,
    ]) {
      if (next < 0) continue
      const q = point(next),
        nextAxis = p.y === q.y ? 0 : 1,
        nextState = next * 2 + nextAxis,
        end = goalAt.get(next)
      if (end && nextAxis === end.axis && (p.x - q.x) * end.dx + (p.y - q.y) * end.dy < 0) continue
      const key = Math.min(i, next) * size + Math.max(i, next)
      if (!visibility.has(key))
        visibility.set(key, obstacles.crossesSegment(p, q) ? Infinity : (trafficCost?.(p, q) ?? 0))
      const cost =
        entry.cost +
        Math.abs(p.x - q.x) +
        Math.abs(p.y - q.y) +
        (axis === nextAxis ? 0 : BEND_COST) +
        visibility.get(key)!
      if (cost >= distance[nextState]) continue
      distance[nextState] = cost
      parent[nextState] = state
      queue.push({ state: nextState, cost, score: cost + heuristic(q) })
    }
  }
  if (!best) return null
  const reverse = []
  let state = best.state
  while (parent[state] !== -1) {
    reverse.push(point(state >> 1))
    state = parent[state]
  }
  const start = roots.get(state)!
  reverse.push(start.stub)
  return svgRoute(simplifyRoute([start.point, ...reverse.reverse(), best.goal.point]))
}
// Reserve both ends so arrowheads never share a landing point with another wire.
export function routeEdges(
  view: GraphView,
  layout: Layout,
  retained: readonly (Route | null)[] = [],
): (Route | null)[] {
  if (!view.edges.length) return []
  const routes = view.edges.map((_, index) => retained[index] ?? null)
  const geometry = obstacleGeometry(view, layout)
  const endpoints = new Map<string, { degree: number; occupied: Map<string, number>; groups: string[] }>()
  const traffic = routeTraffic(routes)
  for (const { from, to } of view.edges)
    for (const id of [from, to]) {
      if (!endpoints.has(id)) endpoints.set(id, { degree: 0, occupied: new Map(), groups: routingGroups(view, id) })
      endpoints.get(id)!.degree++
    }

  const reserve = (index: number, route: Route, count: 1 | -1) => {
    const { from, to } = view.edges[index]
    for (const [id, point] of [[from, route.points[0]], [to, route.points.at(-1)!]] as const) {
      const { occupied } = endpoints.get(id)!
      const key = portKey(point)
      const next = (occupied.get(key) ?? 0) + count
      if (next === 0) occupied.delete(key)
      else occupied.set(key, next)
    }
  }
  routes.forEach((route, index) => { if (route) reserve(index, route, 1) })

  // Reuse the last geometry without retaining a cache for every pair of groups.
  let obstacles: ReturnType<typeof routingObstacles> | undefined
  let previousGroupKey: string | undefined
  const findRoute = (index: number, tracks?: Record<Axis, number[]>) => {
    const edge = view.edges[index]
    const from = endpoints.get(edge.from)!, to = endpoints.get(edge.to)!
    const groups = [...new Set([...from.groups, ...to.groups])].sort()
    const groupKey = JSON.stringify(groups)
    if (!obstacles || groupKey !== previousGroupKey) {
      obstacles = routingObstacles(geometry, groups)
      previousGroupKey = groupKey
    }
    const startSides = portsFor(view, layout, edge.from, obstacles.boxes, from.occupied, from.degree)
    const goalSides = portsFor(view, layout, edge.to, obstacles.boxes, to.occupied, to.degree)
    const preferred = (sides: Generator<Port, undefined>[]) =>
      sides.map((side) => [side.next().value, side.next().value].filter((port) => port !== undefined))
    const firstStarts = preferred(startSides), firstGoals = preferred(goalSides)
    const starts = firstStarts.flat(), goals = firstGoals.flat()
    const cost: SegmentCost = (a, b) => traffic.cost(index, a, b)
    const remaining = (sides: Generator<Port, undefined>[], first: Port[][]) =>
      sides.flatMap((side, i) => [...first[i], ...side])
    return straightRoute(obstacles.boxes, starts, goals, cost) ??
      routeEdge(obstacles, starts, goals, cost, tracks) ??
      (tracks ? null : routeEdge(obstacles, remaining(startSides, firstStarts), remaining(goalSides, firstGoals), cost))
  }

  const save = (index: number, route: Route) => {
    routes[index] = route
    reserve(index, route, 1)
    traffic.set(index, route)
  }
  for (let index = 0; index < routes.length; index++) {
    if (routes[index]) continue
    const route = findRoute(index)
    if (route) save(index, route)
  }

  const conflicts = routes.flatMap((route, index) => {
    if (!route) return []
    const score = traffic.score(index, route)
    return score.some(Boolean) ? [{ index, score }] : []
  }).sort((a, b) => compareTraffic(b.score, a.score) || b.index - a.index)

  for (const { index } of conflicts.slice(0, 24)) {
    const current = routes[index]!
    const nearby = new Set<Wire>()
    const score = traffic.score(index, current, nearby)
    if (!nearby.size) continue
    const tracks: Record<Axis, number[]> = { x: [], y: [] }
    for (const { axis, line, low, high } of [...nearby].slice(0, 12)) {
      tracks[axis].push(line - LANE_GAP, line + LANE_GAP)
      tracks[axis === 'x' ? 'y' : 'x'].push(low - LANE_GAP, high + LANE_GAP)
    }

    reserve(index, current, -1)
    const candidate = findRoute(index, tracks)
    if (candidate && compareTraffic(traffic.score(index, candidate), score) < 0) save(index, candidate)
    else reserve(index, current, 1)
  }
  return routes
}

function labelIntersects(a: Box, b: Box) {
  return a.x < b.x + b.width && a.x + a.width > b.x && a.y < b.y + b.height && a.y + a.height > b.y
}
// Measure the whole text box, including its halo, rather than just the route midpoint.
export function placeEdgeLabel(points: Point[], width: number, height: number, obstacles: Box[]): Box | null {
  const segments = points
    .slice(1)
    .map((b, i) => {
      const a = points[i]
      return { a, b, horizontal: a.y === b.y, length: Math.abs(a.x - b.x) + Math.abs(a.y - b.y) }
    })
    .sort((a, b) => b.length - a.length)
  for (const gap of [4, 12, 24])
    for (const { a, b, horizontal } of segments) {
      const axis = horizontal ? 'x' : 'y',
        size = horizontal ? width : height,
        normal = horizontal ? 'y' : 'x',
        other = horizontal ? height : width,
        low = Math.min(a[axis], b[axis]),
        high = Math.max(a[axis], b[axis]),
        middle = (low + high) / 2

      for (const near of [a[normal] - gap - other, a[normal] + gap]) {
        const blockers = obstacles.filter((box) =>
          box[normal] < near + other && box[normal] + box[horizontal ? 'height' : 'width'] > near &&
          box[axis] < Math.max(high, middle + size / 2) &&
          box[axis] + box[horizontal ? 'width' : 'height'] > Math.min(low, middle - size / 2),
        )
        const centers = [
          middle,
          ...blockers.flatMap((box) => [
            box[axis] - size / 2,
            box[axis] + box[horizontal ? 'width' : 'height'] + size / 2,
          ]).filter((value) => value >= low + size / 2 && value <= high - size / 2),
        ].sort((x, y) => Math.abs(x - middle) - Math.abs(y - middle))
        for (const center of centers) {
          const box = horizontal
            ? { x: center - width / 2, y: near, width, height }
            : { x: near, y: center - height / 2, width, height }
          if (!blockers.some((blocker) => labelIntersects(box, blocker))) return box
        }
      }
    }
  return null
}
