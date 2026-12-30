import { changeText, qualification, type Component, type Flow, type Message, type Status } from './model.ts'
import { caption, type Scene } from './projection.ts'

export type Vertex = Status & {
  id: string; kind: string; label?: string; component?: string; targetFunction?: string
  operation?: string; message?: Message; condition?: string; sync?: string; ongoing?: boolean
}
export type Transition = Status & {
  id: string; from: string; to: string; outcome?: string; primary?: boolean; retry?: boolean
}

export function lower(flow: Flow) {
  if (flow.vertices) return { vertices: flow.vertices, transitions: flow.transitions! }
  const vertices: Vertex[] = [{ id: 'start', kind: 'start' }]
  const transitions: Transition[] = []
  let step = 0
  function append(from: string, vertex: Vertex, outcome?: string) {
    vertices.push(vertex)
    transitions.push({ id: String(transitions.length), from, to: vertex.id, outcome })
    return vertex.id
  }
  const call = (from: string, message: Message, outcome?: string) =>
    append(from, { id: String(++step), kind: 'interaction', message }, outcome)
  let tail = 'start'
  for (const [i, item] of flow.steps.entries()) {
    if (!('decision' in item)) {
      tail = call(tail, item)
      continue
    }
    const branch = append(tail, { id: 'decision' + i, kind: 'decision', label: item.decision })
    const arms = (['yes', 'no'] as const).map(key =>
      item[key].reduce((from, m, j) => call(from, m, j === 0 ? key : undefined), branch))
    if (i === flow.steps.length - 1) {
      for (const from of arms) append(from, { id: 'end' + from, kind: 'end' })
      return { vertices, transitions }
    }
    tail = append(arms[0], { id: 'merge' + i, kind: 'merge' })
    transitions.push({ id: String(transitions.length), from: arms[1], to: tail })
  }
  append(tail, { id: 'end', kind: 'end' })
  return { vertices, transitions }
}

export function workflowScene(flow: Flow, components: Map<string, Component>): Scene {
  const { vertices, transitions } = lower(flow)
  const scene: Scene = { nodes: [], edges: [], groups: [], workflow: flow.id }
  const ids = new Map(vertices.map(v => [v.id, v]))
  const occurrence = (id: string) => flow.id + ':' + id
  const exit = (id: string) => occurrence(id) + (ids.get(id)?.message ? ':to' : '')
  const historical = (v: Vertex) => flow.change === 'deleted' || v.change === 'deleted' ||
    v.message?.change === 'deleted' || (v.message &&
      [v.message.from, v.message.to].some(id => components.get(id)?.change === 'deleted'))

  // Reuse a participant only along an unambiguous continuation. Every other
  // transition is control flow, never a new service-to-service message.
  const reuse = new Map<string, string>()
  const incoming = new Set<string>(), multiple = new Set<string>()
  for (const t of transitions) {
    if (incoming.has(t.to)) multiple.add(t.to)
    incoming.add(t.to)
  }
  for (const t of transitions) {
    const a = ids.get(t.from)!, b = ids.get(t.to)!
    if (flow.change !== 'deleted' && (historical(a) || historical(b))) continue
    const change = flow.change === 'deleted' ? 'deleted' : t.change
    if (a.message && b.message && a.message.to === b.message.from && !multiple.has(t.to) &&
      !t.outcome && !t.retry && !t.change && !t.evidence?.length) {
      reuse.set(t.to, exit(t.from))
    } else {
      scene.edges.push({
        from: exit(t.from), to: occurrence(t.to), messages: [], kind: 'control',
        label: [changeText(change), qualification(t), t.retry && 'Retry', t.outcome ?? 'Then'].filter(Boolean).join(' · '),
        primary: t.primary, retry: t.retry, change,
      })
    }
  }
  for (const v of vertices) {
    const id = occurrence(v.id), m = v.message
    if (!m) {
      const component = v.component && components.get(v.component)
      const label = [changeText(v.change), qualification(v), component && qualification(component), component && component.name, v.label ?? v.kind,
        v.targetFunction, v.condition, v.sync, v.ongoing && 'ongoing'].filter(Boolean).join(' · ')
      scene.nodes.push({ id, label, kind: v.kind, component: v.component })
      continue
    }
    const from = reuse.get(v.id) ?? id, to = exit(v.id)
    if (from === id) scene.nodes.push({ id, component: m.from, label: components.get(m.from)!.name, kind: 'component' })
    scene.nodes.push({ id: to, component: m.to, label: components.get(m.to)!.name, kind: 'component' })
    const change = historical(v) ? 'deleted' : v.change ?? m.change
    const label = [qualification(v), caption({ ...m, change })].filter(Boolean).join(' · ')
    scene.edges.push({ from, to, kind: m.kind ?? m.details?.mode ?? 'call', label, change,
      primary: m.primary, messages: [m], occurrence: id })
  }
  return scene
}
