import { useLayoutEffect, useRef, useState } from 'react'
import { createLayoutClient } from '../diagram/layout/layout-client'
import { Button } from '../../ui/button'
import { cn } from '../../lib/utils'
import { connectionPaint } from './change-badge'
import { edgeStyles } from '../diagram/diagram-elements'
import { FlowPath } from '../diagram/flow-path'
import { roundedRoute, type DiagramLayout } from '../diagram/layout/layout-model'
import LayoutWorker from '../diagram/layout/layout.worker.ts?worker&inline'
import { changeKind } from './model'
import type { Presentation } from './architecture'
import type { Scene } from './projection'

const boundary = (id: string) => 'boundary:' + id
const measure = (el: Element) => ({ width: (el as HTMLElement).offsetWidth, height: (el as HTMLElement).offsetHeight })

export function Overview({ scene, toggle, nodes, card, inspect, selected, exporting, compact, aspect = 1.8 }: Presentation & {
  scene: Scene; toggle: (group: string) => void
}) {
  const [result, setResult] = useState<{ scene: Scene; aspect: number; drawing?: DiagramLayout }>()
  const sample = useRef<HTMLDivElement>(null)
  useLayoutEffect(() => {
    const controller = new AbortController()
    const { signal } = controller
    const client = createLayoutClient(() => new LayoutWorker())
    document.fonts.ready.then(async () => {
      if (signal.aborted) return
      const samples = sample.current!.children
      const drawing = await client.layout({
        kind: 'architecture', compact, workflow: !!scene.workflow, aspect, direction: 'RIGHT',
        nodes: [
          ...scene.nodes.map(({ id, parent, kind }, i) => ({
            id, parent: parent && boundary(parent), kind, ...measure(samples[i]),
          })),
          ...scene.groups.map(({ id, parent }, i) => ({
            id: boundary(id), parent: parent && boundary(parent), kind: 'boundary',
            ...measure(samples[scene.nodes.length + i]),
          })),
        ],
        edges: scene.edges.map(({ from, to, label, primary, retry, kind }, i) => ({
          from, to, label, primary, retry, reply: kind === 'reply' && !scene.workflow, ...measure(samples[scene.nodes.length + scene.groups.length + i]),
        })),
      }, signal)
      if (!signal.aborted) setResult({ scene, aspect, drawing })
    }).catch(() => {
      if (signal.aborted) return
      setResult({ scene, aspect })
      if (exporting) Object.assign(window, { laytraceExport: [] })
    }).finally(client.dispose)
    return () => { controller.abort(); client.dispose() }
  }, [scene, aspect, exporting, compact])

  function heading(id: string, label: string, expanded: boolean) {
    return exporting ? <span className="arch-group-title">{label}</span> :
      <Button unstyled data-group-toggle={id} aria-expanded={expanded} className="arch-group-title"
        onClick={() => toggle(id)} aria-label={(expanded ? 'Collapse ' : 'Expand ') + label}>
        {label} <span aria-hidden>{expanded ? '−' : '+'}</span>
      </Button>
  }
  function face({ id, component, kind, label, group, vertex }: Scene['nodes'][number]) {
    if (kind === 'component') return card(component!, id)
    if (group) return heading(group, label, false)
    const content = <span>{label}</span>
    const node = component && nodes.get(component)
    if (!node && !vertex?.evidence?.length) return <div className="arch-shape">{content}</div>
    const active = selected?.occurrence ? selected.occurrence === id : selected && 'node' in selected && selected.node === node
    return <Button unstyled className="arch-shape" aria-pressed={!!active}
      onClick={() => inspect(node ? { node, vertex, occurrence: id, method: node.functions?.find(fn => fn.id === vertex?.targetFunction) }
        : { control: label, evidence: vertex?.evidence, occurrence: id })}>{content}</Button>
  }
  const names = new Map(scene.nodes.map(n => [n.id, n.label]))
  const links = scene.edges.map(({ from, to, messages, kind, change, occurrence, primary, retry, label, evidence }) => {
    const title = names.get(from) + ' → ' + names.get(to) + (label ? ' · ' + label : '')
    const active = !!selected && !('node' in selected) && (occurrence && selected.occurrence
      ? selected.occurrence === occurrence : 'messages' in selected && messages.includes(selected.messages[0]))
    const paint = connectionPaint(change, kind !== 'reply')
    const control = kind === 'control'
    const dashed = control || kind === 'reply' || kind === 'event' || kind === 'async' || change === 'deleted'
    const wire = dashed ? {
      ...paint.wire, stroke: control && !change ? 'var(--color-muted-foreground)' : paint.wire.stroke,
      strokeDasharray: retry ? '8 4 2 4' : control ? '3 5' : kind === 'reply' ? '9 4' : '5 4',
      strokeWidth: primary ? 3 : 2, strokeOpacity: 1,
    } : paint.wire
    return {
      title, active, wire, underlay: !dashed ? paint.underlay : undefined, stream: !dashed ? paint.stream : undefined,
      className: cn('arch-caption', control ? 'arch-control' : 'arch-label', primary && 'font-bold',
        change && 'change-' + changeKind[change]),
      open: messages.length ? () => inspect({ messages, occurrence, workflow: scene.workflow })
        : evidence?.length && occurrence ? () => inspect({ control: title, evidence, occurrence }) : undefined,
    }
  })
  if (result?.scene !== scene || result.aspect !== aspect) return <>
    <p role="status">Arranging components…</p>
    <div inert ref={sample} className="arch-sample">
      {scene.nodes.map(n => <div data-kind={n.kind} key={n.id}>{face(n)}</div>)}
      {scene.groups.map(g => <div key={boundary(g.id)}>{heading(g.id, g.name + ' · ' + g.kind, true)}</div>)}
      {links.map(({ className }, i) => <span className={className} key={i}>{scene.edges[i].label}</span>)}
    </div>
  </>
  if (!result.drawing) return <div className="arch-extra-list max-w-xl" data-layout={exporting ? undefined : 'fallback'}>
    <p role="alert">Diagram layout failed. Try a smaller view to separate paths and labels.</p>
    {scene.nodes.map(n => <div key={n.id} data-kind={n.kind} className="relative my-2">{face(n)}</div>)}
    {links.map(({ title, open }, i) => open ? <Button unstyled className="arch-extra" key={i} onClick={open}>{title}</Button>
      : <p key={i}>{title}</p>)}
  </div>
  const { layout, routes } = result.drawing
  function position(id: string) {
    const { x, y, width, height } = layout.positions.get(id)!
    return { left: x - layout.left!, top: y - layout.top!, width, height }
  }
  return <div data-layout={scene.workflow ? 'workflow' : 'overview'} className="relative mx-auto"
    style={{ width: layout.width, height: layout.height }}>
    {scene.groups.map(g => <div key={g.id} data-group={g.id} data-boundary={g.kind}
      style={position(boundary(g.id))}>{heading(g.id, g.name + ' · ' + g.kind, true)}</div>)}
    <svg className="absolute overflow-visible" style={{ left: -layout.left!, top: -layout.top! }} width="1" height="1" aria-hidden>
      {routes.map((route, i) => route && <g key={i} fill="none" onClick={links[i].open} className={links[i].open && edgeStyles.edge}>
        <defs><marker id={'arch-tip-' + i} markerUnits="userSpaceOnUse" viewBox="0 0 6 6" markerWidth="12" markerHeight="12" refX="6" refY="3" orient="auto">
          <path fill={links[i].wire.stroke} d="M0 0 L6 3 L0 6 Z" />
        </marker></defs>
        <FlowPath path={roundedRoute(route)} style={links[i].wire} underlay={links[i].underlay} stream={links[i].stream}
          className={cn(edgeStyles.wire, links[i].active && edgeStyles.selectedWire)} interactionWidth={links[i].open ? 18 : 0} markerEnd={'url(#arch-tip-' + i + ')'} />
      </g>)}
    </svg>
    {scene.nodes.map(n => <div className="absolute" data-kind={n.kind} data-occurrence={n.id}
      key={n.id} style={position(n.id)}>{face(n)}</div>)}
    {routes.map((route, i) => {
      if (!route?.label) return null
      const { title, active, className, open } = links[i]
      const style = { left: route.label.style.left - layout.left!, top: route.label.style.top - layout.top! }
      return open ? <Button unstyled key={i} data-occurrence={scene.edges[i].occurrence}
        className={className} aria-pressed={active} aria-label={title} style={style} onClick={open}>{route.label.text}</Button> :
        <span key={i} className={className} style={style}>{route.label.text}</span>
    })}
  </div>
}
