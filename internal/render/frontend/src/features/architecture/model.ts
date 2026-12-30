import type { Vertex, Transition } from './workflow.ts'
import type { Graph, GraphEdge } from '../../lib/graph.types.ts'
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

export type Selection =
  | { occurrence?: string; node: Component; method?: Method; endpoint?: Details & Status }
  | { occurrence?: string; messages: Message[]; step?: number; workflow?: string }

export function workflows(doc: Diagram): Flow[] {
  const operations = new Map(doc.connections.map(c => [c.id, c]))
  const resolve = (call: Call): Message => 'operation' in call
    ? { ...operations.get(call.operation)!, condition: call.condition } : call
  function branch(step: Decision<Call>, key: 'yes' | 'no') {
    return step[key].map(call => ({ ...resolve(call), branch: step.decision + ' ' + key }))
  }
  if (doc.schemaVersion === 2) return doc.workflows.map(flow => {
    const vertices = flow.vertices.map(v => v.kind !== 'interaction' ? v : {
      ...v, message: resolve(v.operation ? { operation: v.operation, condition: v.condition } : { ...v.message!, condition: v.condition }),
    })
    return { ...flow, vertices, steps: vertices.flatMap(v => v.message ?? []) }
  })
  return (doc.workflows ?? []).map(flow => ({
    ...flow,
    steps: flow.steps.map(step => 'decision' in step
      ? { ...step, yes: branch(step, 'yes'), no: branch(step, 'no') } : resolve(step)),
  }))
}

function calls(flow: Workflow) {
  return flow.steps.flatMap(step => 'decision' in step ? [...step.yes, ...step.no] : [step])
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

// Graph evidence can deduplicate identical labels. Keep the authored operations in order.
export function overview(view: View, root?: Graph) {
  const pairs = new Map<string, Connection[]>()
  for (const m of view.connections) {
    const key = m.from + ':' + m.to
    const group = pairs.get(key)
    if (group) group.push(m)
    else pairs.set(key, [m])
  }
  const edges: GraphEdge[] = root?.edges ?? [...pairs.values()].map(([{ from, to }]) =>
    ({ from, to, kind: 'connects_to', evidence: [] }))
  const operations = edges.map(e => pairs.get(e.from + ':' + e.to)!)
  const graph: Graph = {
    nodes: root?.nodes ?? view.nodes.map(({ id, name, change }) => ({ id, name, type: 'component', change: change && changeKind[change] })),
    edges: edges.map((edge, i) => {
      const group = operations[i]
      const label = group.length === 1 ? group[0].label : group.length + ' operations'
      const symbols = new Set(group.flatMap(m => m.change ? [changeIndicators[changeKind[m.change]].symbol] : []))
      const prefix = symbols.size ? [...symbols].join(' ') + ' ' : ''
      return { ...edge, evidence: [{ source: 'diagram', label: prefix + label }] }
    }),
  }
  return { graph, operations }
}

export function search(doc: Diagram, text: string) {
  const query = normalizeSearch(text)
  const terms = searchWords(text)
  const results: { name: string; context: string; path: string; selection: Selection; rank: number }[] = []
  function visit(view: View, path: string, trail: string[]) {
    function add(name: string, context: string, selection: Selection) {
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
    for (const m of view.connections) {
      const target = view.nodes.find(n => n.id === m.to)!
      add(m.details?.endpoint ? routeName(m.details) : m.label, target.name, { messages: [m] })
    }
    if (view === doc) {
      for (const flow of workflows(doc)) {
        const interactions = flow.vertices?.filter(v => v.message)
        calls(flow).forEach((m, index) => {
          const occurrence = flow.id + ':' + (interactions?.[index].id ?? index + 1)
          if (!('id' in m)) {
            add(m.details?.endpoint ? routeName(m.details) : m.label, flow.name, { messages: [m], occurrence, step: flow.vertices ? undefined : index + 1, workflow: flow.id })
          }
        })
      }
    }
  }
  visit(doc, '', [])
  return results.sort((a, b) => a.rank - b.rank)
}
