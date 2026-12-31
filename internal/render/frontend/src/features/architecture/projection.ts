import { changeText, participants, qualification, type Component, type Diagram, type Flow, type Group, type Message, type Scope, type Status, type View } from './model.ts'
import type { Vertex } from './workflow.ts'

export type Scene = {
  nodes: { id: string; label: string; kind: string; component?: string; group?: string; parent?: string; vertex?: Vertex }[]
  edges: (Status & { from: string; to: string; label: string; kind: string; messages: Message[]; primary?: boolean; retry?: boolean; occurrence?: string })[]
  groups: { id: string; name: string; kind: string; parent?: string }[]
  workflow?: string
}

export function caption(m: Message) {
  const cue = m.kind === 'reply' ? 'Reply' : m.kind === 'event' || m.details?.mode === 'async' ? 'Async' : ''
  return [changeText(m.change), qualification(m), cue, m.label, m.outcome, m.condition].filter(Boolean).join(' · ')
}

// Visit each group once, parent first, even when the file lists children first.
function subtree(groups: Group[] = [], focus?: Group) {
  const children = new Map<string | undefined, Group[]>()
  for (const g of groups) {
    const siblings = children.get(g.parent)
    if (siblings) siblings.push(g)
    else children.set(g.parent, [g])
  }
  const queue = focus ? [focus] : children.get(undefined) ?? []
  for (const g of queue) for (const child of children.get(g.id) ?? []) queue.push(child)
  return queue
}

export function members(doc: Diagram, scope?: Scope, focus?: Group): View {
  if (!scope) return doc
  const ids = new Set(focus ? subtree(scope.groups, focus).flatMap(g => g.members) : scope.nodes)
  const links = new Set(scope.connections)
  let connections = doc.connections.filter(c => links.has(c.id!))
  if (focus) {
    connections = connections.filter(c => ids.has(c.from) || ids.has(c.to))
    for (const m of connections) { ids.add(m.from); ids.add(m.to) }
  }
  return { nodes: doc.nodes.filter(n => ids.has(n.id)), connections }
}

export function project(view: View, scope?: Scope, collapsed = new Set<string>(), focus?: Group, exporting = false): Scene {
  const scene: Scene = { nodes: [], edges: [], groups: [] }
  const owner = new Map<string, string>()
  const hidden = new Map<string | undefined, Group>()
  const counts = new Map<Group, { size: number; internal: number; flags: Set<string> }>()
  for (const g of subtree(scope?.groups, focus)) {
    const parent = g === focus ? undefined : g.parent
    const aggregate = hidden.get(parent) ?? (collapsed.has(g.id) ? g : undefined)
    if (aggregate) hidden.set(g.id, aggregate)
    else scene.groups.push({ id: g.id, name: g.name, kind: g.kind, parent })
    for (const id of g.members) owner.set(id, g.id)
  }
  for (const node of view.nodes) {
    const parent = owner.get(node.id)
    const aggregate = hidden.get(parent)
    if (aggregate) {
      const count = counts.get(aggregate) ?? { size: 0, internal: 0, flags: new Set<string>() }
      count.size++
      count.flags.add(qualification(node)).add(changeText(node.change))
      counts.set(aggregate, count)
    } else scene.nodes.push({ id: node.id, label: node.name, component: node.id, kind: 'component', parent })
  }
  const pairs = new Map<string, Scene['edges'][number]>()
  const primary = new Set(scope?.primaryPath)
  const endpoint = (id: string, group?: Group) => group ? 'group:' + group.id : id
  for (const [i, m] of view.connections.entries()) {
    const source = hidden.get(owner.get(m.from)), target = hidden.get(owner.get(m.to))
    if (source && source === target) {
      const count = counts.get(source)!
      count.internal++
      count.flags.add(qualification(m)).add(changeText(m.change))
      continue
    }
    const from = endpoint(m.from, source), to = endpoint(m.to, target)
    const { change } = m
    const kind = m.kind ?? (m.details?.mode === 'async' ? 'async' : 'call')
    // Static readers cannot open the Inspector to unpack legacy bundles.
    const key = scope || exporting ? String(i) : JSON.stringify([m.from, m.to, kind, change, m.outcome, m.evidence])
    const bundle = pairs.get(key)
    if (bundle) {
      bundle.messages.push(m)
      bundle.label = [changeText(change), kind === 'async' && 'Async', bundle.messages.length + ' operations'].filter(Boolean).join(' · ')
    } else {
      const edge = { from, to, label: caption(m), messages: [m], kind, change, occurrence: m.id ?? 'edge:' + i,
        primary: m.primary || primary.has(m.id!) }
      pairs.set(key, edge)
      scene.edges.push(edge)
    }
  }
  for (const [g, count] of counts) scene.nodes.push({
    id: 'group:' + g.id, group: g.id, kind: 'group', parent: g === focus ? undefined : g.parent,
    label: [g.name, g.kind, count.size + ' members', count.internal && count.internal + ' internal', ...count.flags].filter(Boolean).join(' · '),
  })
  return scene
}

export type Location = {
  selector: string; scope?: Scope; focus?: Group; flow?: Flow; trail: Component[]; catalog: View; view: View; invalid?: boolean
}

export function locate(doc: Diagram, flows: Flow[], params: URLSearchParams): Location {
  const fallback = doc.schemaVersion === 2 ? doc.defaultView : 'overview'
  const requested = [...params].map(([key, value]) => key === 'view' ? value :
    key === 'workflow' || key === 'component' ? key + ':' + value : '')
  function resolve(selector: string): Location | undefined {
    const location: Location = { selector, trail: [], catalog: doc, view: doc }
    if ((selector === 'overview' || selector === 'view:overview') && doc.schemaVersion === 1) return location
    if (selector.startsWith('workflow:')) {
      location.flow = flows.find(f => selector === 'workflow:' + f.id)
      if (!location.flow) return
      if (location.flow.vertices) {
        const ids = new Set(participants(location.flow))
        location.view = { nodes: doc.nodes.filter(n => ids.has(n.id)), connections: location.flow.vertices.flatMap(v => v.message ?? []) }
      }
      return location
    }
    if (selector.startsWith('component:')) {
      for (const id of selector.slice('component:'.length).split('/')) {
        const node = location.catalog.nodes.find(n => n.id === id)
        if (!node?.internals) return
        location.trail.push(node)
        location.view = location.catalog = node.internals
      }
      return location
    }
    if (doc.schemaVersion !== 2) return
    const scope = doc.views.find(v => selector === 'view:' + v.id || selector.startsWith('group:' + v.id + '/'))
    if (!scope) return
    const focus = scope.groups?.find(g => selector === 'group:' + scope.id + '/' + g.id)
    if (!focus && selector.startsWith('group:')) return
    return { ...location, scope, focus, view: members(doc, scope, focus) }
  }
  return (requested.length <= 1 && resolve(requested[0] ?? fallback)) || { ...resolve(fallback)!, invalid: true }
}

export function hashFor(selector: string) {
  if (selector === 'overview') return ''
  return selector.startsWith('workflow:') || selector.startsWith('component:')
    ? selector.replace(':', '=') : 'view=' + encodeURIComponent(selector)
}
