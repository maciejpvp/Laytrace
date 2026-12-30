import { changeText, qualification, type Component, type Diagram, type Flow, type Group, type Message, type Scope, type Status, type View } from './model.ts'

export type Scene = {
  nodes: { id: string; label: string; kind: string; component?: string; group?: string; parent?: string }[]
  edges: (Status & { from: string; to: string; label: string; kind: string; messages: Message[]; primary?: boolean; retry?: boolean; occurrence?: string })[]
  groups: { id: string; name: string; kind: string; parent?: string }[]
  workflow?: string
}

export function caption(m: Message) {
  const cue = m.kind === 'reply' ? 'Reply' : m.kind === 'event' || m.details?.mode === 'async' ? 'Async' : ''
  return [changeText(m.change), qualification(m), cue, m.label, m.outcome, m.condition].filter(Boolean).join(' · ')
}

export function members(doc: Diagram, scope?: Scope, focus?: Group): View {
  if (!scope) return doc
  const ids = new Set(scope.nodes), links = new Set(scope.connections)
  let connections = doc.connections.filter(c => links.has(c.id!))
  if (focus) {
    const groups = new Map(scope.groups!.map(g => [g.id, g]))
    ids.clear()
    for (const g of groups.values()) {
      let parent: Group | undefined = g
      while (parent && parent !== focus) parent = groups.get(parent.parent!)
      if (parent) for (const id of g.members) ids.add(id)
    }
    connections = connections.filter(c => ids.has(c.from) || ids.has(c.to))
    for (const m of connections) { ids.add(m.from); ids.add(m.to) }
  }
  return { nodes: doc.nodes.filter(n => ids.has(n.id)), connections }
}

export function project(view: View, scope?: Scope, collapsed = new Set<string>(), focus?: Group): Scene {
  const scene: Scene = { nodes: [], edges: [], groups: [] }
  const groups = new Map(scope?.groups?.map(g => [g.id, g]))
  const owner = new Map<string, Group>()
  for (const group of groups.values()) for (const id of group.members) owner.set(id, group)
  const hidden = new Map<string, string>()
  const visible = new Set<Group>()
  const counts = new Map<Group, { size: number; internal: number }>()
  for (const component of view.nodes) {
    const { id, name } = component
    const ancestors: Group[] = []
    for (let group = owner.get(id); group; group = groups.get(group.parent!)) {
      ancestors.unshift(group)
      if (group === focus) break
    }
    if (focus && ancestors[0] !== focus) ancestors.length = 0
    for (const group of ancestors) {
      if (collapsed.has(group.id)) {
        const count = counts.get(group) ?? { size: 0, internal: 0 }
        count.size++
        counts.set(group, count)
        hidden.set(id, group.id)
        break
      }
      visible.add(group)
    }
    if (!hidden.has(id)) scene.nodes.push({ id, label: name, component: id, kind: 'component', parent: ancestors.at(-1)?.id })
  }
  for (const g of visible) scene.groups.push({ id: g.id, name: g.name, kind: g.kind, parent: g === focus ? undefined : g.parent })
  const deleted = new Set(view.nodes.filter(n => n.change === 'deleted').map(n => n.id))
  const pairs = new Map<string, Scene['edges'][number]>()
  const primary = new Set(scope?.primaryPath)
  const endpoint = (id: string) => hidden.has(id) ? 'group:' + hidden.get(id) : id
  for (const [i, m] of view.connections.entries()) {
    const from = endpoint(m.from), to = endpoint(m.to)
    if (from === to && hidden.has(m.from)) {
      counts.get(groups.get(hidden.get(m.from)!)!)!.internal++
      continue
    }
    const change = deleted.has(m.from) || deleted.has(m.to) ? 'deleted' : m.change
    const kind = m.kind ?? (m.details?.mode === 'async' ? 'async' : 'call')
    // Retain legacy operation bundles only for matching semantics and endpoints.
    const key = JSON.stringify([m.from, m.to, kind, change, m.outcome, m.evidence, scope && i])
    const bundle = pairs.get(key)
    if (bundle) {
      bundle.messages.push(m)
      bundle.label = [changeText(change), kind === 'async' && 'Async', bundle.messages.length + ' operations'].filter(Boolean).join(' · ')
    } else {
      const edge = { from, to, label: caption({ ...m, change }), messages: [m], kind, change, occurrence: m.id ?? 'edge:' + i,
        primary: m.primary || primary.has(m.id!) }
      pairs.set(key, edge)
      scene.edges.push(edge)
    }
  }
  for (const [g, count] of counts) scene.nodes.push({
    id: 'group:' + g.id, group: g.id, kind: 'group', parent: g === focus ? undefined : g.parent,
    label: [g.name, g.kind, count.size + ' members', count.internal && count.internal + ' internal'].filter(Boolean).join(' · '),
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
      return location.flow ? location : undefined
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
