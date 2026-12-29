import { useEffect, useState } from 'react'
import type { Graph } from '../../lib/graph.types'
import { buildHierarchy, edgeCaption, flowDescriptions, projectGraph } from '../../lib/graph-projection'
import { createLayoutClient } from '../diagram/layout/layout-client'
import { edgeCaptionHeight } from '../diagram/layout/dimensions'
import { roundedRoute, type DiagramLayout } from '../diagram/layout/layout-model'
import LayoutWorker from '../diagram/layout/layout.worker.ts?worker&inline'
import type { Presentation } from './architecture'

function overviewLayout(graph: Graph, signal: AbortSignal) {
  const tree = buildHierarchy(graph, 'after', 'workflow')
  const view = projectGraph(tree, 'infra', new Set(), new Set())
  // Group projection normally elides self calls. Here every component is a leaf.
  view.edges = graph.edges.map(edge => ({ from: edge.from, to: edge.to, kind: 'connects_to', originals: [edge] }))
  const context = document.createElement('canvas').getContext('2d')!
  context.font = '500 14px ' + getComputedStyle(document.documentElement).fontFamily
  const widths = new Map(view.edges.map(edgeCaption).map(text => [text, Math.ceil(context.measureText(text).width) + 4]))
  const client = createLayoutClient(() => new LayoutWorker())
  signal.addEventListener('abort', client.dispose)
  return client.layout({ view, widths, direction: 'RIGHT' }, signal).then(result => ({ ...result, widths }))
    .finally(client.dispose)
}

export function Overview({ graph, nodes, card, inspect }: Presentation & { graph: Graph }) {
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
  function connection(i: number) {
    const edge = graph.edges[i]
    const title = nodes.get(edge.from)!.name + ' → ' + nodes.get(edge.to)!.name
    const text = flowDescriptions([edge]).map(d => [d.label, d.details].filter(Boolean).join('\n')).join('\n\n')
    return { title, text, open: () => inspect(title, text) }
  }
  return <div data-layout="overview">
    <div className="relative mx-auto" style={{ width: right - left, height: bottom - top }}>
      <div className="absolute" style={{ left: -left, top: -top }}>
        <svg className="absolute overflow-visible" width="1" height="1" aria-hidden>
          <defs><marker id="arch-tip" markerWidth="7" markerHeight="7" refX="6" refY="3" orient="auto">
            <path fill="var(--color-primary)" d="M0 0 L6 3 L0 6 Z" />
          </marker></defs>
          {routes.map((route, i) => route && <path key={i} d={roundedRoute(route)} fill="none"
            stroke="var(--color-primary)" strokeWidth="2" markerEnd="url(#arch-tip)" />)}
        </svg>
        {[...layout.positions].map(([id, { x, y, width, height }]) =>
          <div className="absolute" key={id} style={{ left: x, top: y, width, height }}>{card(id)}</div>)}
        {routes.map((route, i) => route?.label && <button className="arch-label" key={i}
          style={route.label.style} onClick={connection(i).open}>{route.label.text}</button>)}
      </div>
    </div>
    {routes.map((route, i) => {
      const evidence = graph.edges[i].evidence
      if (route?.label && evidence.length === 1 && route.label.text === evidence[0].label) return null
      const { title, open } = connection(i)
      return <button className="arch-extra" key={i} onClick={open}>{title} · {evidence.map(e => e.label).join(' / ')}</button>
    })}
  </div>
}
