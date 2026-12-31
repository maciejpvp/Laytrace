import type { Vertex, Transition } from './workflow.ts'
import type { Resource } from '../../lib/graph.types.ts'
import { normalizeSearch, searchRank, searchWords } from '../../lib/fuzzy-search.ts'
import { changeIndicators } from '../../lib/graph-view.ts'

export const changeKind = {
  created: 'create', modified: 'update', deleted: 'delete', unchanged: 'unchanged', 'not-modified': 'unchanged',
} as const
type Evidence = { file: string; symbol?: string; line?: number; basis: string; reason?: string; applicability?: string }
export type EvidenceSet = { evidence?: Evidence[]; dependsOn?: string[] }
export type Status = EvidenceSet & { change?: keyof typeof changeKind }

export function qualification({ evidence }: EvidenceSet) {
  return [...new Set(evidence?.filter(e => e.basis !== 'observed').map(e => e.basis))].join(', ')
}

export function changeText(change: Status['change']) {
  if (!change) return ''
  return changeIndicators[changeKind[change]].symbol + ' ' + (change === 'not-modified' ? 'unchanged' : change)
}

type Fields = Record<string, string>
export type Shape = string | Fields
export type Notes = {
  description?: string
  source?: string
  code?: string
  errors?: Fields
  sections?: { title: string; text: string }[]
}
type Contract = Notes & Status & { input?: Shape; output?: Shape }
export type Method = Contract & { id: string; name: string }
export type Details = Notes & {
  method?: string
  endpoint?: string
  protocol?: string
  authentication?: string
  mode?: 'sync' | 'async'
  targetFunction?: string
  request?: Shape
  response?: Shape
}
export type Component = Contract & {
  id: string
  name: string
  role?: string
  responsibility?: string
  technology?: string
  identifiers?: string[]
  icon?: string
  functions?: Method[]
  responsibilities?: string[]
  configuration?: Fields
  endpoints?: (Details & Status)[]
  internals?: View
}
export type Message = Status & {
  from: string; to: string; label: string; description?: string; details?: Details
  kind?: string; outcome?: string; primary?: boolean
  condition?: string; branch?: string
}
export type Connection = Omit<Message, 'condition' | 'branch'> & { id?: string }
type Call = Message | { operation: string; condition?: string }
type Decision<T> = { decision: string; yes: T[]; no: T[] }
export type Workflow<T = Message> = Status & { id: string; name: string; steps: (T | Decision<T>)[] }
export type View = { nodes: Component[]; connections: Connection[] }
export type Group = { id: string; name: string; kind: string; parent?: string; members: string[]; collapsed?: boolean }
export type Scope = EvidenceSet & {
  id: string; name: string; kind: string; environment?: string; nodes: string[]; connections: string[]; groups?: Group[]; primaryPath?: string[]
}
type Catalog = {
  schemaVersion: 2; defaultView: string; views: Scope[]
  workflows: (Status & { id: string; name: string; applicability?: string; vertices: Vertex[]; transitions: Transition[] })[]
  comparison?: { base?: string; target?: string; scope?: string; limitation?: string }
}
export type Diagram = View & { title: string; source?: string } & (
  | { schemaVersion: 1; workflows?: Workflow<Call>[] }
  | Catalog
)
export type Flow = Workflow & { applicability?: string; vertices?: Vertex[]; transitions?: Transition[] }

export type SearchSelection =
  | { occurrence?: string; node: Component; method?: Method; endpoint?: Details & Status; vertex?: Vertex }
  | { occurrence?: string; messages: Message[]; step?: number; workflow?: string }
export type Selection = SearchSelection | { occurrence: string; control: string; evidence: EvidenceSet['evidence'] }

// Legacy definitions can remove a handler or participant without marking every call.
function markHistory<T extends Message>(m: T, components: Map<string, Component>): T {
  const target = components.get(m.to)
  const removed = components.get(m.from)?.change === 'deleted' || target?.change === 'deleted' ||
    (m.details?.targetFunction && target?.functions?.some(fn => fn.id === m.details?.targetFunction && fn.change === 'deleted'))
  return removed && m.change !== 'deleted' ? { ...m, change: 'deleted' } : m
}

// Resolve identity and history before narrowing the catalog for display or search.
export function prepareView<T extends View>(view: T): T {
  const components = new Map(view.nodes.map(n => [n.id, n]))
  const seen = new Set<string>(), repeated = new Set<string>()
  for (const { name } of view.nodes) {
    if (seen.has(name)) repeated.add(name)
    seen.add(name)
  }
  return { ...view, connections: view.connections.map(m => markHistory(m, components)), nodes: view.nodes.map(n => ({
    ...n, name: repeated.has(n.name) ? n.name + ' · ' + n.id : n.name,
    internals: n.internals && prepareView(n.internals),
  })) }
}

export function workflows(doc: Diagram): Flow[] {
  const operations = new Map(doc.connections.map(c => [c.id, c]))
  if (doc.schemaVersion === 2) return doc.workflows.map(flow => {
    const vertices = flow.vertices.map(v => {
      if (v.kind !== 'interaction') return v
      const m = v.operation ? operations.get(v.operation)! : v.message!
      return { ...v, message: {
        ...m, condition: v.condition, label: [v.label, m.label].filter(Boolean).join(' · '),
        change: flow.change === 'deleted' ? 'deleted' as const : v.change ?? m.change,
        evidence: v.evidence ? [...m.evidence ?? [], ...v.evidence] : m.evidence,
      } }
    })
    return { ...flow, vertices, steps: vertices.flatMap(v => v.message ?? []) }
  })
  const components = new Map(doc.nodes.map(n => [n.id, n]))
  const resolve = (call: Call): Message => markHistory('operation' in call
    ? { ...operations.get(call.operation)!, condition: call.condition } : call, components)
  function branch(step: Decision<Call>, key: 'yes' | 'no') {
    return step[key].map(call => ({ ...resolve(call), branch: step.decision + ' ' + key }))
  }
  return (doc.workflows ?? []).map(flow => ({
    ...flow,
    steps: flow.steps.map(step => 'decision' in step
      ? { ...step, yes: branch(step, 'yes'), no: branch(step, 'no') } : resolve(step)),
  }))
}

function calls(flow: Workflow) {
  return flow.steps.flatMap(step => 'decision' in step ? [...step.yes, ...step.no] : [step])
}

export function comparisonNotice(doc: Diagram, flows: Flow[], scope?: Scope) {
  if (doc.schemaVersion === 2) {
    const c = doc.comparison
    if (!c) return scope?.kind === 'review' ? 'No comparison baseline · changes unavailable' : ''
    return [c.base && c.base + ' → ' + c.target, c.scope, c.limitation].filter(Boolean).join(' · ')
  }
  function changes(view: View): boolean {
    return view.connections.some(m => m.change) || view.nodes.some(n => n.change ||
      n.functions?.some(f => f.change) || n.endpoints?.some(e => e.change) || n.internals && changes(n.internals))
  }
  return changes(doc) || flows.some(f => f.change || calls(f).some(m => m.change))
    ? 'Authored changes · baseline unspecified' : ''
}

export function participants(flow: Flow) {
  if (flow.vertices) return [...new Set(flow.vertices.flatMap(v => v.message ? [v.message.from, v.message.to] : v.component ?? []))]
  return [...new Set(calls(flow).flatMap(message => [message.from, message.to]))]
}

export function interaction(target: Component, details: Details = {}) {
  const handler = target.functions?.find(fn => fn.id === details.targetFunction)
  return {
    ...details, handler,
    request: details.request ?? handler?.input,
    response: details.response ?? handler?.output,
    errors: details.errors ?? handler?.errors,
    source: details.source ?? handler?.source,
  }
}

export const routeName = (details: Details) => [details.method, details.endpoint].filter(Boolean).join(' ')

export function componentResource({ id, name, change, icon }: Component): Resource {
  const service = icon?.startsWith('aws:') ? icon.slice(4) : undefined
  return { id, name, type: 'component', change: change && changeKind[change], provider: service && 'aws', service }
}

export function search(doc: Diagram, text: string, flows = workflows(doc)) {
  const query = normalizeSearch(text)
  const terms = searchWords(text)
  const results: { name: string; context: string; path: string; selection: SearchSelection; rank: number }[] = []
  function visit(view: View, path: string, trail: string[]) {
    function add(name: string, context: string, selection: SearchSelection) {
      const label = 'messages' in selection ? selection.messages[0].label : ''
      const rank = searchRank({ name: normalizeSearch(name), fields: [searchWords(name + ' ' + label), searchWords(context)] }, query, terms)
      if (Number.isFinite(rank)) results.push({ name, context: [...trail, context].join(' / '), path, selection, rank })
    }
    for (const node of view.nodes) {
      add(node.name, [node.role ?? 'Component', node.id, node.technology, ...node.identifiers ?? []].filter(Boolean).join(' · '), { node })
      for (const method of node.functions ?? []) add(method.name, node.name, { node, method })
      for (const endpoint of node.endpoints ?? []) add(routeName(endpoint), node.name, { node, endpoint })
      if (node.internals) visit(node.internals, path ? path + '/' + node.id : node.id, [...trail, node.name])
    }
    const nodes = new Map(view.nodes.map(n => [n.id, n]))
    const workflowOnly = new Set<string>()
    if (view === doc) {
      const visible = doc.schemaVersion === 2 ? new Set(doc.views.flatMap(v => v.connections)) : undefined
      for (const flow of flows) {
        const interactions = flow.vertices?.filter(v => v.message)
        calls(flow).forEach((m, index) => {
          const v = interactions?.[index]
          if (v?.operation && !visible?.has(v.operation)) workflowOnly.add(v.operation)
          else if ('id' in m && !v?.label) return
          const occurrence = flow.id + ':' + (v?.id ?? index + 1)
          add(m.details?.endpoint ? routeName(m.details) : m.label, flow.name, { messages: [m], occurrence, step: flow.vertices ? undefined : index + 1, workflow: flow.id })
        })
      }
    }
    for (const m of view.connections) {
      if (m.id && workflowOnly.has(m.id)) continue
      add(m.details?.endpoint ? routeName(m.details) : m.label, nodes.get(m.to)!.name, { messages: [m] })
    }
  }
  visit(doc, '', [])
  return results.sort((a, b) => a.rank - b.rank)
}
