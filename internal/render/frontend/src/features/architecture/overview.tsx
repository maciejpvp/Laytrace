import { useEffect, useState } from 'react'
import type { Graph } from '../../lib/graph.types'
import { buildHierarchy, edgeCaption, projectGraph } from '../../lib/graph-projection'
import { createLayoutClient } from '../diagram/layout/layout-client'
import { Button } from '../../ui/button'
import { cn } from '../../lib/utils'
import { connectionPaint } from './change-badge'
import { edgeStyles } from '../diagram/diagram-elements'
import { FlowPath } from '../diagram/flow-path'
import { edgeCaptionFontSize, edgeCaptionHeight } from '../diagram/layout/dimensions'
import { roundedRoute, type DiagramLayout } from '../diagram/layout/layout-model'
import LayoutWorker from '../diagram/layout/layout.worker.ts?worker&inline'
import { changeKind, type Message } from './model'
import type { Presentation } from './architecture'

function overviewLayout(graph: Graph, signal: AbortSignal) {
  const tree = buildHierarchy(graph, 'after', 'workflow')
  const view = projectGraph(tree, 'infra', new Set(), new Set())
  // Group projection normally elides self calls. Here every component is a leaf.
  view.edges = graph.edges.map(edge => ({ from: edge.from, to: edge.to, kind: 'connects_to', originals: [edge] }))
  const context = document.createElement('canvas').getContext('2d')!
  context.font = edgeCaptionFontSize + 'px ' + getComputedStyle(document.documentElement).fontFamily
  const widths = new Map(view.edges.map(edgeCaption).map(text => [text, Math.ceil(context.measureText(text).width) + 4]))
  const client = createLayoutClient(() => new LayoutWorker())
  signal.addEventListener('abort', client.dispose)
  return client.layout({ view, widths, direction: 'RIGHT' }, signal).then(result => ({ ...result, widths }))
    .finally(client.dispose)
}

export function Overview({ graph, operations, nodes, card, inspect, selected }: Presentation & { graph: Graph; operations: Message[][] }) {
  const [scene, setScene] = useState<DiagramLayout & { widths: Map<string, number> }>()
  const [failed, setFailed] = useState(false)
  useEffect(() => {
    const controller = new AbortController()
    overviewLayout(graph, controller.signal).then(setScene, () => {
      if (!controller.signal.aborted) {
        setFailed(true)
        Object.assign(window, { laytraceExport: [] })
      }
    })
    return () => controller.abort()
  }, [graph])
  if (!scene) return <p role="status">{failed ? 'Diagram layout failed' : 'Arranging components…'}</p>

  const { layout, routes, widths } = scene
  let left = layout.left ?? 0, top = layout.top ?? 0
  let right = left + layout.width, bottom = top + layout.height
  for (const route of routes) {
    if (!route?.label) continue
    const { text, style } = route.label
    left = Math.min(left, style.left)
    top = Math.min(top, style.top)
    right = Math.max(right, style.left + widths.get(text)!)
    bottom = Math.max(bottom, style.top + edgeCaptionHeight)
  }
  const links = graph.edges.map((edge, i) => {
    const title = nodes.get(edge.from)!.name + ' → ' + nodes.get(edge.to)!.name
    const active = !!selected && 'messages' in selected && operations[i].includes(selected.messages[0])
    const [first] = operations[i]
    const change = operations[i].every(m => m.change === first.change) ? first.change : undefined
    const color = change && 'change-' + changeKind[change]
    return { title, active, color, paint: connectionPaint(change), open: () => inspect({ messages: operations[i] }) }
  })
  return <div data-layout="overview">
    <div className="relative mx-auto" style={{ width: right - left, height: bottom - top }}>
      <div className="absolute" style={{ left: -left, top: -top }}>
        <svg className="absolute overflow-visible" width="1" height="1" aria-hidden>
          {routes.map((route, i) => route && <g key={i} fill="none" onClick={links[i].open} className={edgeStyles.edge}>
            <defs><marker id={'arch-tip-' + i} markerUnits="userSpaceOnUse" viewBox="0 0 6 6" markerWidth="14" markerHeight="14" refX="6" refY="3" orient="auto">
              <path fill={links[i].paint.wire.stroke} d="M0 0 L6 3 L0 6 Z" />
            </marker></defs>
            <FlowPath path={roundedRoute(route)} style={links[i].paint.wire} underlay={links[i].paint.underlay} stream={links[i].paint.stream}
              className={cn(edgeStyles.wire, links[i].active && edgeStyles.selectedWire)} interactionWidth={18} markerEnd={'url(#arch-tip-' + i + ')'} />
          </g>)}
        </svg>
        {[...layout.positions].map(([id, { x, y, width, height }]) =>
          <div className="absolute" key={id} style={{ left: x, top: y, width, height }}>{card(id)}</div>)}
        {routes.map((route, i) => route?.label && <Button unstyled key={i}
          className={cn(edgeStyles.edgeLabel, links[i].color, 'arch-label pointer-events-auto cursor-pointer rounded-xs hover:text-primary focus-visible:ring-2 focus-visible:ring-ring aria-pressed:text-primary')}
          aria-pressed={links[i].active} aria-label={links[i].title + ' · ' + route.label.text}
          style={route.label.style} onClick={links[i].open}>{route.label.text}</Button>)}
      </div>
    </div>
    {routes.map((route, i) => {
      const label = graph.edges[i].evidence[0].label
      if (route?.label && route.label.text === label) return null
      const { title, open, active } = links[i]
      return <Button unstyled className="arch-extra" aria-pressed={active} key={i} onClick={open}>{title} · {label}</Button>
    })}
  </div>
}
