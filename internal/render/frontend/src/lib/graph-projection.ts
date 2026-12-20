import type {
  Graph,
  GraphEdge,
  GraphView,
  Group,
  Hierarchy,
  HierarchyItem,
  ProjectedEdge,
  ProjectedItem,
  Resource,
  Service,
  Topology,
  ViewMode,
} from './graph.types.ts'
import { flowStages } from './flow-stages.ts'
import { displayChange, shortResourceType } from './graph-view.ts'
import type { FlowStage } from './flow-stages.ts'


export const defaultTopology = 'after'

const services: Record<string, readonly [string, string]> = {
  iot: ['IoT', '#52bfb4'],
  kinesisfirehose: ['Firehose', '#ae8adc'],
  cloudfront: ['CloudFront', '#898de1'],
  batch: ['Batch', '#dc9458'],
  cognito: ['Cognito', '#ce8fa6'],
  ecr: ['ECR', '#c79968'],
  glue: ['Glue', '#a38bce'],
  athena: ['Athena', '#ad88d1'],
  s3: ['S3', '#39afa4'],
  lambda: ['Lambda', '#cf9c66'],
  iam: ['IAM', '#c8799e'],
  ecs: ['ECS', '#829bd4'],
  'api-gateway': ['API Gateway', '#aa8dd0'],
  appsync: ['AppSync', '#ad88d1'],
  ec2: ['EC2', '#6da7af'],
  rds: ['RDS', '#729bd0'],
  elb: ['Elastic Load Balancing', '#6da7af'],
  cloudwatch: ['CloudWatch', '#bc87b8'],
  eventbridge: ['EventBridge', '#bf83a0'],
  sqs: ['SQS', '#c7a05d'],
  sns: ['SNS', '#ce8fa6'],
  dynamodb: ['DynamoDB', '#729bd0'],
  'step-functions': ['Step Functions', '#a38bce'],
  opensearch: ['OpenSearch', '#8a9ed7'],
}

const compare = (a: { id: string }, b: { id: string }) => a.id.localeCompare(b.id)
const minimumGroupSize = 4
export const isFlow = ({ kind }: Pick<GraphEdge, 'kind'>) => kind === 'triggers' || kind === 'connects_to'
const stageKey = ({ rank, input, output }: FlowStage) => `${rank}:${Number(input)}:${Number(output)}`
export const activeEdges = (graph: Graph, state: Topology) =>
  graph.edges.filter((e) => !e.state || e.state === state)

// Mixed reports retain CloudFormation type names on CDK resources.
export const isCDKPreviewResource = (provider: Graph['previewProvider'], resource: Resource) =>
  provider === 'aws-cdk' || (provider === 'mixed' && resource.provider === 'aws' && resource.type.includes('::'))

export function dependentTopology(change: Resource['change'], current: Topology, afterOnly = false): Topology {
  if (afterOnly || change === 'create') return 'after'
  return change === 'replace' || change === 'delete' ? 'before' : current
}

export function downstreamDependencies(edges: readonly GraphEdge[], resourceId: string) {
  const incoming = new Map<string, GraphEdge[]>()
  for (const edge of edges) {
    if (edge.kind !== 'depends_on') continue
    const dependents = incoming.get(edge.to)
    if (dependents) dependents.push(edge)
    else incoming.set(edge.to, [edge])
  }

  const nodes = new Set([resourceId])
  const links = new Set<GraphEdge>()
  for (const id of nodes) {
    for (const edge of incoming.get(id) ?? []) {
      links.add(edge)
      nodes.add(edge.from)
    }
  }
  nodes.delete(resourceId)
  return { nodes, edges: links }
}

// Check actual resources before collapsing groups. Two-way module links can be acyclic.
export function dependencyCycles(edges: readonly GraphEdge[]) {
  const stages = flowStages(edges.filter(({ kind }) => kind === 'depends_on'))
  return new Set([...stages].filter(([, stage]) => stage.cyclic).map(([id]) => id))
}

export const isAppSyncAPI = (node?: Resource | null) =>
  node?.type === 'AWS::AppSync::GraphQLApi' || node?.type === 'aws:appsync/graphQLApi:GraphQLApi'

export const serviceFor = ({ provider, service: id = '' }: Pick<Resource, 'provider' | 'service'> = {}): Service => {
  if (provider !== 'aws')
    return {
      id: provider || 'unknown',
      name: provider ? provider[0].toUpperCase() + provider.slice(1) : 'Unknown',
      icon: null,
      color: '#91a5bd',
    }
  const service = services[id]
  return {
    id: 'aws:' + id,
    name: service?.[0] || id || 'AWS',
    icon: service && id !== 'appsync' ? id : null,
    color: service?.[1] || '#91a5bd',
  }
}

const connectedServices = (edges: readonly GraphEdge[], nodes: ReadonlyMap<string, Resource>) => {
  const servicesByResource = new Map<string, Map<string, Service>>()
  const eventSources = new Map<string, Map<string, Service>>()
  const add = (connections: typeof servicesByResource, id: string, neighbor: string) => {
    const node = nodes.get(neighbor)
    if (!node?.service) return
    const service = serviceFor(node)
    if (!connections.has(id)) connections.set(id, new Map())
    connections.get(id)!.set(service.id, service)
  }
  for (const edge of edges) {
    if (!isFlow(edge) || edge.from === edge.to) continue
    add(servicesByResource, edge.from, edge.to)
    add(servicesByResource, edge.to, edge.from)
    if (edge.kind === 'triggers') add(eventSources, edge.to, edge.from)
  }
  return { neighbors: servicesByResource, eventSources }
}

// Descriptions belong to evidence; grouping must not discard individual routes or filters.
type DescribedEdge = { evidence?: GraphEdge['evidence']; originals?: { evidence?: GraphEdge['evidence'] }[] }

export const isTerraformRoute = ({ source, label }: GraphEdge['evidence'][number]) =>
  source === 'terraform_api_route' && !!label

export const flowDescriptions = (edges: readonly DescribedEdge[]) => {
  const descriptions = new Map<string, { label: string; details: string }>()
  for (const edge of edges)
    for (const original of edge.originals || [edge])
      for (const proof of original.evidence || []) {
        if (proof.label || proof.details) {
          const value = { label: proof.label || 'Details', details: proof.details || '' }
          descriptions.set(JSON.stringify(value), value)
        }
      }
  return [...descriptions.values()].sort(
    (a, b) => a.label.localeCompare(b.label) || a.details.localeCompare(b.details),
  )
}
export const edgeCaption = (edge: DescribedEdge) => {
  const originals = edge.originals || [edge]
  if (originals.length > 1 && originals.every(({ evidence }) => evidence?.every(isTerraformRoute))) {
    const count = originals.reduce((total, { evidence }) =>
      total + new Set(evidence?.map(({ label }) => label)).size, 0)
    if (count > 1) return `${count} routes`
  }
  const descriptions = flowDescriptions([edge]),
    label = descriptions[0]?.label || ''
  const text = Array.from(label),
    short = text.length > 40 ? text.slice(0, 39).join('') + '…' : label
  const count = edge.originals?.length || 1
  return [
    short + (descriptions.length > 1 ? ' +' + (descriptions.length - 1) : ''),
    count > 1 ? '×' + count : '',
  ]
    .filter(Boolean)
    .join(' · ')
}

const makeGroup = (
  id: string,
  name: string,
  stack: string,
  node: Resource | null = null,
  support = false,
): Group => ({
  id,
  name,
  stack,
  node,
  group: true,
  support,
  children: [],
  members: new Set(node ? [node.id] : []),
  parent: null,
})

const attach = (item: HierarchyItem, parent: Group) => {
  item.parent = parent
  parent.children.push(item)
}

const groupServices = (
  items: Map<string, HierarchyItem>,
  resourceItems: Map<string, HierarchyItem>,
  nodes: ReadonlyMap<string, Resource>,
  edges: readonly GraphEdge[],
  flowEdges: readonly GraphEdge[],
  mode: ViewMode,
) => {
  const { neighbors, eventSources } = connectedServices(edges, nodes)
  const stages = flowStages(flowEdges)
  // A supporting resource can follow its service's stage if the linked peers agree.
  const supportStages = new Map<string, string | null>()
  for (const { from, to, kind } of edges) {
    if (kind !== 'depends_on') continue
    for (const [support, peer] of [[from, to], [to, from]]) {
      if (stages.has(support)) continue
      const stage = stages.get(peer), a = resourceItems.get(support), b = resourceItems.get(peer)
      if (!stage || stage.cyclic || !a?.node || !b?.node || a.parent !== b.parent ||
        a.node.provider !== b.node.provider || a.node.service !== b.node.service) continue
      const key = stageKey(stage)
      const previous = supportStages.get(support)
      supportStages.set(support, previous === undefined || previous === key ? key : null)
    }
  }
  const addConnectionGroup = (parent: Group, key: string, name: string, members: HierarchyItem[]) => {
    const subgroup = makeGroup(`connections:${JSON.stringify([parent.id, key])}`, name, parent.stack, null, true)
    subgroup.service = parent.service
    subgroup.connectionGroup = true
    items.set(subgroup.id, subgroup)
    attach(subgroup, parent)
    for (const item of members) attach(item, subgroup)
    return subgroup
  }
  const groupByServiceSet = (parent: Group, leaves: HierarchyItem[]) => {
    const signatures = new Map<string, { services: Service[]; members: HierarchyItem[] }>()
    for (const item of leaves) {
      const connections = neighbors.get(item.id)
      if (!connections?.size) continue
      const services = [...connections.values()].sort(compare)
      const key = JSON.stringify(services.map(({ id }) => id))
      const bucket = signatures.get(key)
      if (bucket) bucket.members.push(item)
      else signatures.set(key, { services, members: [item] })
    }
    for (const [key, { services, members }] of signatures) {
      if (members.length < minimumGroupSize || members.length === parent.children.length) continue
      const name = services.map(({ name }) => name).sort((a, b) => a.localeCompare(b)).join(' + ')
      addConnectionGroup(parent, key, name, members)
    }
    parent.children = parent.children.filter((child) => child.parent === parent)
  }
  for (const parent of [...items.values()]) {
    if (!parent.group) continue
    const services = new Map<string, { service: Service; leaves: HierarchyItem[] }>()
    for (const item of parent.children) {
      if (item.group || isAppSyncAPI(item.node) || (mode === 'flow' && !item.node.service) ||
        (isAppSyncAPI(parent.node) && item.node.service === 'appsync')) continue
      const service = serviceFor(item.node)
      const change = displayChange(item.node)
      const stage = stages.get(item.id)
      if (stage?.cyclic) continue
      const key = stage ? stageKey(stage) : supportStages.get(item.id)
      const id = `service:${JSON.stringify([parent.id, service.id, change, key])}`
      const bucket = services.get(id)
      if (bucket) bucket.leaves.push(item)
      else services.set(id, { service, leaves: [item] })
    }
    if (mode === 'infra') {
      // Keep repeated resource types separate so links inside one service remain visible.
      for (const [id, { service, leaves }] of [...services]) {
        if (leaves.length < 2 * minimumGroupSize) continue
        const types = new Map<string, HierarchyItem[]>()
        for (const item of leaves) {
          const type = item.node!.type
          if (!types.has(type)) types.set(type, [])
          types.get(type)!.push(item)
        }
        const repeated = [...types].filter(([, members]) => members.length >= minimumGroupSize)
        if (repeated.length < 2) continue
        services.delete(id)
        for (const [type, members] of repeated) {
          const name = service.name + ' · ' + shortResourceType(members[0].node!)
          services.set(`service:${JSON.stringify([id, type])}`, { service: { ...service, name }, leaves: members })
        }
      }
    }
    for (const [id, { service, leaves }] of services) {
      if (leaves.length < minimumGroupSize) continue
      const group = makeGroup(id, service.name, parent.stack, null, true)
      group.service = service
      items.set(group.id, group)
      attach(group, parent)
      for (const item of leaves) attach(item, group)

      const bySource = new Map<string, { service: Service; members: HierarchyItem[] }>()
      for (const item of leaves) {
        for (const source of eventSources.get(item.id)?.values() ?? []) {
          const bucket = bySource.get(source.id)
          if (bucket) bucket.members.push(item)
          else bySource.set(source.id, { service: source, members: [item] })
        }
      }
      // Prefer the shared trigger with the most members when a resource has multiple event sources.
      const triggers = [...bySource.values()].sort((a, b) => b.members.length - a.members.length || compare(a.service, b.service))
      for (const { service: source, members } of triggers) {
        const available = members.filter((item) => item.parent === group)
        if (available.length < minimumGroupSize || available.length === leaves.length) continue
        const subgroup = addConnectionGroup(group, `events:${source.id}`, `${source.name} events`, available)
        groupByServiceSet(subgroup, available)
      }
      groupByServiceSet(group, leaves.filter((item) => item.parent === group))
    }
    parent.children = parent.children.filter((child) => child.parent === parent)
  }
}

// Groups are a view of ownership, not new infrastructure resources.
export const buildHierarchy = (
  graph: Graph,
  state: Topology = defaultTopology,
  mode: ViewMode | 'workflow' = 'infra',
): Hierarchy => {
  const edges = activeEdges(graph, state),
    nodes = new Map(graph.nodes.map((n) => [n.id, n]))
  const flowEdges = edges.filter(isFlow)
  const flowIDs = new Set(flowEdges.flatMap((e) => [e.from, e.to]))
  if (mode === 'workflow') {
    const roots: HierarchyItem[] = [...nodes.values()].sort(compare).map((node) => ({
      id: node.id, name: node.name, stack: node.stack || 'No stack', node, group: false,
      members: new Set([node.id]), parent: null,
    }))
    const items = new Map(roots.map((item) => [item.id, item]))
    return { roots, items, resourceItems: items, edges, flowIDs, initialExpanded: new Set() }
  }
  const parents = new Map<string, string>()
  for (const e of edges)
    if (
      e.kind === 'contains' &&
      nodes.has(e.from) &&
      nodes.has(e.to) &&
      nodes.get(e.from)?.stack === nodes.get(e.to)?.stack
    )
      parents.set(e.to, e.from)
  if (mode === 'infra') {
    for (const e of edges) {
      const node = nodes.get(e.from), api = nodes.get(e.to)
      if (e.kind === 'depends_on' && node?.service === 'appsync' && !isAppSyncAPI(node) &&
        isAppSyncAPI(api) && node.stack === api?.stack &&
        e.evidence.some((proof) => proof.source === 'appsync_api')) {
        parents.set(e.from, e.to)
      }
    }
  }
  const items = new Map<string, HierarchyItem>(),
    resourceItems = new Map<string, HierarchyItem>(),
    groups = new Map<string, Group>(),
    roots: Group[] = []
  const terraform = graph.previewProvider === 'terraform'
  const groupFor = (address: string, name: string, parent?: Group) => {
    const existing = groups.get(address)
    if (existing) return existing
    const group = makeGroup('stack:' + address, name, address)
    groups.set(address, group)
    items.set(group.id, group)
    if (parent) attach(group, parent)
    else roots.push(group)
    return group
  }
  const stackGroup = (stack: string): Group => {
    const existing = groups.get(stack)
    if (existing) return existing
    if (!terraform) return groupFor(stack, stack)
    let group = groupFor('Terraform root', 'Terraform root')
    if (mode !== 'infra') return group
    const modules = stack.match(/module\.[^.[\]]+(?:\[(?:\d+|"(?:[^"\\]|\\.)*")\])?/g)
    if (modules?.join('.') !== stack) return group
    let address = ''
    for (const module of modules) {
      address = address ? address + '.' + module : module
      group = groupFor(address, module.slice('module.'.length), group)
    }
    return group
  }
  const included = new Set(flowIDs)
  if (mode === 'flow') {
    for (const id of flowIDs) {
      for (let ancestor = parents.get(id); ancestor && !included.has(ancestor); ancestor = parents.get(ancestor))
        included.add(ancestor)
    }
  }
  const parentIDs = new Set<string>()
  for (const [child, parent] of parents) {
    if (mode === 'infra' || !isAppSyncAPI(nodes.get(parent)) || included.has(child))
      parentIDs.add(parent)
  }
  for (const n of [...graph.nodes].sort(compare)) {
    if (mode === 'flow' && !included.has(n.id)) continue
    const stack = n.stack || 'No stack'
    const root = stackGroup(stack)
    if (n.stackRoot) {
      root.node = n
      root.members.add(n.id)
      resourceItems.set(n.id, root)
      continue
    }
    const item: HierarchyItem = parentIDs.has(n.id)
      ? makeGroup('group:' + n.id, n.name, stack, n)
      : { id: n.id, name: n.name, stack, node: n, group: false, members: new Set([n.id]), parent: null }
    items.set(item.id, item)
    resourceItems.set(n.id, item)
  }
  for (const item of [...items.values()]) {
    if (!item.node) continue
    const stack = stackGroup(item.stack)
    if (stack === item) continue
    const parentID = parents.get(item.node.id)
    const owner = parentID ? resourceItems.get(parentID) : undefined
    const parent = owner?.group && owner !== item ? owner : stack
    // Tolerate incomplete/malformed ownership without creating a recursive tree.
    const seen = new Set([item.node.id])
    let ancestor = parents.get(item.node.id),
      cycle = false
    while (ancestor) {
      if (seen.has(ancestor)) {
        cycle = true
        break
      }
      seen.add(ancestor)
      ancestor = parents.get(ancestor)
    }
    attach(item, cycle ? stack : parent)
  }
  groupServices(items, resourceItems, nodes, edges, flowEdges, mode)
  const collect = (item: HierarchyItem): Set<string> => {
    if (item.group) {
      item.children.sort((a, b) => a.name.localeCompare(b.name) || compare(a, b))
      for (const child of item.children) for (const id of collect(child)) item.members.add(id)
    }
    return item.members
  }
  roots.sort(compare)
  for (const root of roots) collect(root)
  const expanded = new Set(
    mode === 'flow' ? [...items.values()].filter((item) => item.group && !item.service).map((item) => item.id) : roots.map((root) => root.id),
  )
  return { roots, items, resourceItems, edges, flowIDs, initialExpanded: expanded }
}

export const revealResource = (tree: Hierarchy, id: string, expanded: Set<string>) => {
  const item = tree.resourceItems.get(id)
  if (!item) return null
  let first = item.parent
  if (!item.group) while (first?.service) first = first.parent
  for (let parent = first; parent; parent = parent.parent) expanded.add(parent.id)
  return item.id
}

export const collapsedServiceAncestor = (item: HierarchyItem | undefined, expanded: ReadonlySet<string>) => {
  if (!item || item.group) return undefined
  let collapsed: Group | undefined
  for (let parent = item.parent; parent?.service; parent = parent.parent) {
    if (!expanded.has(parent.id)) collapsed = parent
  }
  return collapsed
}

export const projectGraph = (
  tree: Hierarchy,
  mode: ViewMode,
  hiddenKinds: ReadonlySet<ProjectedEdge['kind']>,
  expanded: ReadonlySet<string>,
  resourceId?: string,
  connections: boolean | Pick<ReturnType<typeof downstreamDependencies>, 'nodes' | 'edges'> = false,
): GraphView => {
  const items = new Map<string, ProjectedItem>(),
    representatives = new Map<string, string>()
  const focus = resourceId ? tree.resourceItems.get(resourceId) ?? tree.items.get(resourceId) : undefined
  const subset = typeof connections === 'object' ? connections : undefined
  const scope = connections === true ? focus?.members : undefined
  const collapsedService = collapsedServiceAncestor(focus, expanded)
  const visit = (item: HierarchyItem, parent = item.parent) => {
    const open = item.group && expanded.has(item.id)
    const candidates = item === collapsedService
      ? new Set([...item.members].filter((id) => id !== resourceId))
      : item.members
    const members = subset
      ? new Set([...candidates].filter((id) => id === resourceId || subset.nodes.has(id)))
      : candidates
    if (!members.size) return
    const projected = {
      ...(item.group && item.node && !members.has(item.node.id) ? { ...item, node: null } : item),
      parent,
      members,
      expanded: open,
      children: [] as string[],
    }
    items.set(item.id, projected)
    if (!open) {
      for (const id of members) representatives.set(id, item.id)
    } else {
      if (projected.node) representatives.set(projected.node.id, item.id)
      for (const child of item.children) {
        visit(child)
        if (items.has(child.id)) projected.children.push(child.id)
        if (child === collapsedService && focus) {
          visit(focus, item)
          projected.children.push(focus.id)
        }
      }
    }
  }
  for (const root of tree.roots) visit(root)
  const edges: ProjectedEdge[] = [],
    aggregates = new Map<string, ProjectedEdge>()
  for (const original of tree.edges) {
    if (
      original.kind === 'contains' ||
      hiddenKinds.has(original.kind) ||
      (subset && !subset.edges.has(original)) ||
      (scope && !scope.has(original.from) && !scope.has(original.to)) ||
      (mode === 'flow' && !isFlow(original))
    )
      continue
    const from = representatives.get(original.from),
      to = representatives.get(original.to)
    if (!from || !to || from === to) continue
    const key = JSON.stringify([from, to, original.kind, original.state || ''])
    if (!aggregates.has(key)) {
      const edge = { from, to, kind: original.kind, state: original.state, originals: [] }
      aggregates.set(key, edge)
      edges.push(edge)
    }
    aggregates.get(key)!.originals.push(original)
  }
  edges.sort((a, b) =>
    JSON.stringify([a.from, a.to, a.kind, a.state]).localeCompare(
      JSON.stringify([b.from, b.to, b.kind, b.state]),
    ),
  )
  if (scope && focus) {
    const keep = new Set<string>()
    const retain = (id?: string) => {
      for (let item = id ? items.get(id) : undefined; item && !keep.has(item.id); item = item.parent ? items.get(item.parent.id) : undefined)
        keep.add(item.id)
    }
    retain(focus.id)
    for (const id of scope) retain(representatives.get(id))
    for (const edge of edges) {
      retain(edge.from)
      retain(edge.to)
    }
    for (const [id, item] of items) {
      if (keep.has(id)) item.children = item.children.filter((child) => keep.has(child))
      else items.delete(id)
    }
    for (const [id, representative] of representatives)
      if (!keep.has(representative)) representatives.delete(id)
  }
  return { items, roots: tree.roots.map((g) => g.id).filter((id) => items.has(id)), edges, representatives }
}
