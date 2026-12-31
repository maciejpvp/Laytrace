import type { ElkNode } from 'elkjs/lib/elk.bundled.js'
import { elk, elkOptions, toRoute } from '../diagram/layout/elk-layout.ts'
import { layoutBounds } from '../diagram/layout/scene-motion.ts'
import { placeEdgeLabel } from '../diagram/layout/positioned-routing.ts'
import { routeBoxes, routeTraffic } from '../diagram/layout/route-traffic.ts'
import { orthogonalPath, type DiagramLayout, type Point, type Position, type Size } from '../diagram/layout/layout-model.ts'

export type ArchitectureRequest = {
  kind: 'architecture'
  direction: 'RIGHT' | 'DOWN'
  aspect: number
  compact?: boolean
  workflow: boolean
  nodes: (Size & { id: string; parent?: string; kind: string })[]
  edges: (Size & { from: string; to: string; label: string; primary?: boolean; retry?: boolean; reply?: boolean })[]
}

type Box = Point & Size
const intersects = (a: Box, b: Box) => a.x + a.width > b.x && b.x + b.width > a.x &&
  a.y + a.height > b.y && b.y + b.height > a.y

// Extend the orthogonal lead from the bounding rectangle to the diamond's actual side.
function attach(point: Point, next: Point, box: Box, diamond: boolean) {
  const horizontal = point.y === next.y
  const side = horizontal ? 'x' : 'y', span = horizontal ? box.width : box.height
  const sign = Math.sign(next[side] - point[side])
  const distance = Math.abs(next[side] - point[side])
  if (distance < 10 || Math.abs(point[side] - box[side] - (sign > 0 ? span : 0)) > .01) return false
  const offset = horizontal ? (point.y - box.y) / box.height : (point.x - box.x) / box.width
  if (offset < 0 || offset > 1) return false
  if (diamond) point[side] -= sign * span * Math.abs(offset - .5)
  return true
}

async function arrange(request: ArchitectureRequest, direction: string, gap: number, wrap: boolean, folded?: Set<string>) {
  const { nodes, edges, aspect, compact } = request
  const pad = compact ? 10 : 24
  const margin = compact ? 3 : 5
  const edgeGap = compact ? '12' : '20'
  let portGap = compact ? 13 : 16
  // On wider retries, leave room for the innermost caption between concentric self loops.
  if (gap > 24) for (const edge of edges) {
    if (edge.from === edge.to) portGap = Math.max(portGap, edge.width / 2 + margin + 8)
  }
  const byID = new Map(nodes.map(node => [node.id, node]))
  const options = {
    ...elkOptions, 'elk.direction': direction, 'elk.aspectRatio': String(aspect),
    'elk.spacing.nodeNode': String(gap + (compact ? 4 : 12)), 'elk.layered.spacing.nodeNodeBetweenLayers': String(gap),
    'elk.spacing.edgeNode': edgeGap, 'elk.layered.spacing.edgeNodeBetweenLayers': edgeGap,
    'elk.spacing.edgeLabel': '7', 'elk.spacing.edgeEdge': compact ? '14' : '22',
    'elk.spacing.portPort': String(portGap),
    'elk.layered.wrapping.strategy': wrap ? 'MULTI_EDGE' : 'OFF',
  }
  const tree = new Map<string | undefined, ElkNode[]>([[undefined, []]])
  for (const n of nodes) if (n.kind === 'boundary') tree.set(n.id, [])
  for (const n of nodes) tree.get(n.parent)!.push({
    id: 'n:' + n.id, width: n.width, height: n.height,
    children: tree.get(n.id),
    layoutOptions: n.kind === 'boundary' ? {
      ...options,
      'elk.padding': `[top=${n.height + (compact ? 8 : 24)},left=${pad},bottom=${pad},right=${pad}]`,
      'elk.nodeSize.constraints': 'MINIMUM_SIZE',
      'elk.nodeSize.minimum': '(' + n.width + ',' + (n.height + 48) + ')',
    } : {
      'elk.layered.edgeRouting.selfLoopDistribution': 'EQUALLY',
      'elk.nodeSize.constraints': '[PORTS, MINIMUM_SIZE]',
      'elk.nodeSize.minimum': '(' + n.width + ',' + n.height + ')',
    },
  })
  // Rank the first pass through a loop, restoring retry arrows after placement.
  const reverse = (edge: ArchitectureRequest['edges'][number]) =>
    !!(edge.reply || edge.retry) !== !!folded?.has(edge.reply ? edge.to : edge.from)
  const result = await elk.layout<ElkNode>({
    id: 'root', layoutOptions: options, children: tree.get(undefined),
    edges: edges.map(({ from, to, label, width, height, primary, retry }, i) => ({
      id: 'e:' + i, sources: ['n:' + (reverse(edges[i]) ? to : from)], targets: ['n:' + (reverse(edges[i]) ? from : to)],
      layoutOptions: {
        'elk.layered.priority.direction': retry ? '0' : primary ? '12' : '4',
        'elk.layered.priority.straightness': primary ? '12' : '2',
      },
      labels: label ? [{ text: label, width: width + 2 * margin, height: height + 2 * margin }] : [],
    })),
  })
  const positions = new Map<string, Position>()
  const obstacles: Box[] = []
  function place(node: ElkNode, depth: number) {
    const id = node.id.slice(2)
    const box = { x: node.x!, y: node.y!, width: node.width!, height: node.height!, depth }
    positions.set(id, box)
    const item = byID.get(id)!
    obstacles.push(item.kind === 'boundary' ? { ...box, height: item.height } : box)
    node.children?.forEach(child => place(child, depth + 1))
  }
  result.children?.forEach(node => place(node, 0))
  const paths = new Map(result.edges?.map(e => [Number(e.id.slice(2)), e]))
  const routes = edges.map(({ from, to, label }, i) => {
    const edge = paths.get(i)
    const route = edge && toRoute(edge, label, reverse(edges[i]))
    if (!route) return null
    const p = route.points
    if (!attach(p[0], p[1], positions.get(from)!, byID.get(from)?.kind === 'decision') ||
        !attach(p.at(-1)!, p.at(-2)!, positions.get(to)!, byID.get(to)?.kind === 'decision')) return null
    route.d = orthogonalPath(p)
    for (const [j, segment] of routeBoxes([route]).entries()) {
      if (obstacles.some(box =>
        !(j === 0 && box === positions.get(from) || j === p.length - 2 && box === positions.get(to)) &&
        intersects(segment, box))) return null
    }
    return route
  })
  const traffic = routeTraffic(routes)
  if (routes.some((r, i) => !r || traffic.score(i, r)[0] > .01)) return
  obstacles.push(...routeBoxes(routes))
  const bounds = new Map(positions)
  for (const [i, route] of routes.entries()) {
    const { label, width, height } = edges[i]
    if (!route || !label) continue
    const old = route.label?.style
    const hint = old && { x: old.left - 4, y: old.top - 4, width: width + 2 * margin, height: height + 2 * margin }
    const box = hint && !obstacles.some(other => intersects(hint, other)) ? hint :
      placeEdgeLabel(route.points, width + 2 * margin, height + 2 * margin, obstacles)
    if (!box) return
    route.label = { text: label, style: { left: box.x + margin, top: box.y + margin } }
    obstacles.push(box)
    bounds.set('caption:' + i, { ...box, depth: 0 })
  }
  return { routes, layout: { ...layoutBounds(bounds, routes), positions } }
}

// Fold long chains for placement only. toRoute restores the authored arrow direction.
function exportFolds({ nodes, edges }: ArchitectureRequest) {
  const links = edges.filter(e => !e.reply)
  const targets = new Set(links.map(e => e.to))
  const roots = nodes.filter(n => n.kind !== 'boundary' && !targets.has(n.id))
  const depth = new Map(roots.map(n => [n.id, 0]))
  for (let i = 0; i < 3; i++) {
    for (const { from, to } of links) if (depth.get(from) === i && !depth.has(to)) depth.set(to, i + 1)
  }
  const first = new Set<string>(), middle = new Set<string>()
  for (const [id, d] of depth) (d < 2 ? first : middle).add(id)
  return middle.size ? [['RIGHT', middle], ['LEFT', first]] as const : []
}

export async function layoutArchitecture(request: ArchitectureRequest): Promise<DiagramLayout> {
  const { direction, workflow, nodes, aspect } = request
  let best: DiagramLayout | undefined
  const extent = ({ layout }: DiagramLayout) => request.compact
    ? Math.max(layout.width + 24, (layout.height + 64) * aspect)
    : Math.max(layout.width, (layout.height + 100) * aspect)
  const wrap = workflow && nodes.length >= 5
  const gap = request.compact ? (workflow ? 12 : 10) : 24
  const attempts = [
    [direction, gap, wrap, aspect],
    ...(request.compact && !workflow ? exportFolds(request).map(([axis, set]) =>
      [axis, gap, false, aspect, set] as const) : [[direction, gap, true, wrap ? aspect * 1.6 : aspect] as const]),
    [direction, 24, false, aspect],
    [direction, 58, false, aspect],
    ['DOWN', 40, false, aspect],
  ] as const
  for (const [axis, spacing, wrapLayers, ratio, folded] of attempts) {
    if (best && spacing > gap) break
    if (wrapLayers && nodes.length < 4) continue
    try {
      const scene = await arrange({ ...request, aspect: ratio }, axis, spacing, wrapLayers, folded)
      if (scene && (!best || extent(scene) < extent(best))) best = scene
      if (best && !request.compact && (workflow && wrapLayers || best.layout.width <= (best.layout.height + 120) * aspect * 1.18)) break
    } catch {
      // ELK cannot wrap all combinations of cycles and branches. Retry without cuts.
    }
  }
  if (!best) throw new Error('Unable to separate all paths and labels')
  return best
}
