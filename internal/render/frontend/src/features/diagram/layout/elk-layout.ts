import type { ElkExtendedEdge, ElkNode, ElkPoint } from 'elkjs/lib/elk.bundled.js'
import type { GraphView } from '../../../lib/graph.types.ts'
import type { DiagramLayout, Position, Route } from './layout-model.ts'

import { CARD, GROUP_HEADER_HEIGHT, edgeCaptionHeight, edgeCaptionPadding } from './dimensions.ts'
import ELK from 'elkjs/lib/elk.bundled.js'
import { edgeCaption, isFlow } from '../../../lib/graph-projection.ts'
import { flowStages } from '../../../lib/flow-stages.ts'
import { routeEdges, simplifyRoute } from './positioned-routing.ts'
import { labelRoutes, layoutBounds } from './scene-motion.ts'

const elkSpacing = {
  'elk.spacing.nodeNode': '36',
  'elk.layered.spacing.nodeNodeBetweenLayers': '52',
  'elk.spacing.edgeEdge': '14',
  'elk.layered.spacing.edgeEdgeBetweenLayers': '14',
  'elk.spacing.edgeNode': '14',
  'elk.spacing.portPort': '16',
}

const elkOptions = {
  ...elkSpacing,
  'elk.algorithm': 'layered',
  'elk.hierarchyHandling': 'INCLUDE_CHILDREN',
  'elk.json.shapeCoords': 'ROOT',
  'elk.json.edgeCoords': 'ROOT',
  'elk.edgeRouting': 'ORTHOGONAL',
  'elk.layered.mergeEdges': 'false',
  'elk.layered.mergeHierarchyEdges': 'false',
}

const elkGroupOptions = {
  ...elkSpacing,
  'elk.padding': `[top=${GROUP_HEADER_HEIGHT + 28},left=28,bottom=28,right=28]`,
}

const elk = new ELK()
const nodeId = (id: string) => `node:${id}`

const toElkNode = (view: GraphView, id: string): ElkNode => {
  const item = view.items.get(id)!
  const dimensions = item.expanded
    ? { layoutOptions: elkGroupOptions, children: item.children.map((child) => toElkNode(view, child)) }
    : CARD
  return { id: nodeId(id), ...dimensions }
}

// ELK coordinates can differ by a few floating point units along a straight segment.
const round = (value: number) => Math.round(value * 1e5) / 1e5
const toPoint = ({ x, y }: ElkPoint) => ({ x: round(x), y: round(y) })
const samePoint = (a: ElkPoint, b: ElkPoint) => a.x === b.x && a.y === b.y

const toRoute = (edge: ElkExtendedEdge, text: string, reversed: boolean): Route | null => {
  const sections = edge.sections ?? []
  let section = sections.find((entry) => !entry.incomingSections?.length)
  if (!section) return null

  const raw: ElkPoint[] = []
  const byId = new Map(sections.map((entry) => [entry.id, entry]))
  while (section) {
    for (const point of [section.startPoint, ...(section.bendPoints ?? []), section.endPoint]) {
      const next = toPoint(point)
      const previous = raw.at(-1)
      if (!previous || !samePoint(previous, next)) raw.push(next)
    }
    const next: string | undefined = section.outgoingSections?.[0]
    section = next ? byId.get(next) : undefined
  }
  if (
    raw.length < 2 ||
    raw.slice(1).some((point, index) => point.x !== raw[index].x && point.y !== raw[index].y)
  )
    return null

  const points = simplifyRoute(raw)
  if (points.length < 2) return null
  if (reversed) points.reverse()
  const d = points
    .map((point, index) => {
      if (index === 0) return `M${point.x} ${point.y}`
      return point.x === points[index - 1].x ? `V${point.y}` : `H${point.x}`
    })
    .join(' ')
  const title = edge.labels?.[0]
  const label =
    title?.x !== undefined && title.y !== undefined
      ? {
          text,
          style: { left: title.x + edgeCaptionPadding, top: title.y + edgeCaptionPadding },
        }
      : undefined
  return { points, d, label }
}

// Assign supporting cards to the nearest flow participant in the dependency graph.
const dependencyRanks = (view: GraphView) => {
  const ranks = new Map([...flowStages(view.edges.filter(isFlow))].map(([id, stage]) => [id, stage.rank]))
  const neighbors = new Map<string, { id: string; offset: number }[]>()
  for (const edge of view.edges) {
    if (edge.kind !== 'depends_on') continue
    for (const [from, to, offset] of [[edge.from, edge.to, -1], [edge.to, edge.from, 1]] as const) {
      if (!neighbors.has(from)) neighbors.set(from, [])
      neighbors.get(from)!.push({ id: to, offset })
    }
  }
  const pending = [...ranks.keys()].sort()
  for (const id of pending) {
    for (const { id: neighbor, offset } of neighbors.get(id) ?? []) {
      if (ranks.has(neighbor)) continue
      ranks.set(neighbor, ranks.get(id)! + offset)
      pending.push(neighbor)
    }
  }
  return ranks
}

export const layoutDiagram = async (
  view: GraphView,
  measureText: (text: string) => number,
  direction: 'DOWN' | 'RIGHT' = 'RIGHT',
): Promise<DiagramLayout> => {
  const captions = view.edges.map(edgeCaption)
  const deferredLabels = direction === 'RIGHT' && view.edges.some((edge, index) => edge.kind === 'depends_on' && captions[index])
  const ranks = direction === 'RIGHT' ? dependencyRanks(view) : new Map<string, number>()
  const reversed = new Set<number>()
  const result = await elk.layout<ElkNode>({
    id: 'root',
    layoutOptions: { ...elkOptions, 'elk.direction': direction },
    children: view.roots.map((id) => toElkNode(view, id)),
    edges: view.edges.flatMap<ElkExtendedEdge>(({ from, to, kind }, index) => {
      const fromRank = ranks.get(from), toRank = ranks.get(to)
      const auxiliary = kind === 'depends_on' && fromRank !== undefined && toRank !== undefined
      if (auxiliary && fromRank === toRank) return []
      const reverse = auxiliary && fromRank > toRank
      if (reverse) reversed.add(index)
      const caption = captions[index]
      const priority = kind === 'triggers' ? '8' : kind === 'connects_to' ? '4' : '0'
      return [{
        id: String(index),
        sources: [nodeId(reverse ? to : from)],
        targets: [nodeId(reverse ? from : to)],
        layoutOptions: direction === 'RIGHT' ? {
          'elk.layered.priority.direction': priority,
          'elk.layered.priority.shortness': priority,
          'elk.layered.priority.straightness': priority,
        } : undefined,
        labels: caption && !(deferredLabels && kind === 'depends_on')
          ? [
              {
                text: caption,
                width: Math.ceil(measureText(caption)) + 2 * edgeCaptionPadding,
                height: edgeCaptionHeight + 2 * edgeCaptionPadding,
              },
            ]
          : [],
      }]
    }),
  })

  const positions = new Map<string, Position>()
  const place = (node: ElkNode, depth: number) => {
    positions.set(node.id.slice('node:'.length), {
      ...toPoint({ x: node.x ?? 0, y: node.y ?? 0 }),
      width: node.width ?? 0,
      height: node.height ?? 0,
      depth,
    })
    node.children?.forEach((child) => place(child, depth + 1))
  }
  result.children?.forEach((node) => place(node, 0))

  const retained = Array<Route | null>(view.edges.length).fill(null)
  for (const edge of result.edges ?? []) {
    const index = Number(edge.id)
    retained[index] = toRoute(edge, captions[index], reversed.has(index))
  }
  const routes = routeEdges(view, layoutBounds(positions), retained)
  const layout = layoutBounds(positions, routes)
  return { layout, routes: labelRoutes(view, layout, routes, measureText) }
}
