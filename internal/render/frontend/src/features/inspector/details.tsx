import { ArrowRight, ChevronRight } from 'lucide-react'
import type { MouseEventHandler, ReactNode } from 'react'
import { DetailSection, DetailSections, Metadata, type MetadataRow } from '../../components/detail-sections'
import { ServiceIcon } from '../../components/service-icon'
import { flowDescriptions, serviceFor } from '../../lib/graph-projection'
import { changeIndicators, changeLabels, changeSummary, countLabel, displayChange, relationNames, replacementOrderLabels, serviceIconSrc, shortResourceType, topologyNames } from '../../lib/graph-view'
import type { ChangeRule, EdgeKind, Evidence as EdgeEvidence, GraphEdge, HierarchyItem, ResourcesById, Service, ServiceIcons } from '../../lib/graph.types'
import { Box } from '../../ui/box'
import { Button } from '../../ui/button'
import { Icon } from '../../ui/icon'
import { List } from '../../ui/list'
import { ListItem } from '../../ui/list-item'
import { Text } from '../../ui/text'
import { type Endpoint, groupBySharedEndpoint, groupDependenciesByService, groupRelations } from './relation-groups'
import type { OpenRelation, OpenResource } from './use-inspector'

const replacementReasonLabels = {
  tainted: 'Resource was tainted',
  requested: 'Replacement was requested',
  triggered: 'Triggered by a change to another resource',
}

const relationNotes: Record<EdgeKind, string> = {
  triggers: 'Configured event or invocation route.',
  connects_to: 'Source configuration references the target. The reference does not specify read or write direction.',
  depends_on: 'The source depends on the target during deployment. A dependency does not imply data flow.',
  contains: 'Parent and child relationship in the infrastructure hierarchy.',
}

export const inspectorServiceIconSrc = (service: Service, icons: ServiceIcons) =>
  service.id === 'aws:appsync' && Object.hasOwn(icons, 'appsync') ? icons.appsync : serviceIconSrc(service, icons)

const styles = {
  metadata: '[&>dl>div]:grid-cols-[auto_minmax(0,1fr)]',
  dependencyTitle: 'flex min-w-0 items-center gap-1.5 [&_img]:size-4 [&_.service-icon]:size-4',
  row: 'connection-item block h-auto min-h-8 w-full rounded-sm px-1.5 py-1 text-left text-xs',
  memberRow: 'grid grid-cols-[1rem_0.75rem_minmax(0,1fr)_auto_auto] items-center gap-1.5 [&_.service-icon]:size-4',
  rowName: 'block min-w-0 truncate font-medium',
  relationEndpoint: 'flex min-w-0 items-center gap-1.5 [&_.service-icon]:size-4',
  rowCaption: 'block min-w-0 truncate text-[11px] leading-4 text-muted-foreground',
  note: 'mb-1.5 text-xs text-muted-foreground',
  connection: 'border-b py-1.5 last:border-0',
  connectionTitle: 'text-xs font-semibold',
  evidenceGroup: 'space-y-1 border-t py-1.5 text-xs first:border-0',
  evidenceDetails: 'whitespace-pre-wrap wrap-anywhere text-muted-foreground',
  evidenceProperty: 'block font-mono whitespace-pre-wrap wrap-anywhere text-foreground',
}

type ResourceDisplay = { byId: ResourcesById; icons: ServiceIcons }

export function ResourceDetails({ item, links, byId, icons, onResource, onEdges, changeRules }: ResourceDisplay & {
  item: HierarchyItem
  links: GraphEdge[]
  onResource: OpenResource
  onEdges: OpenRelation
  changeRules?: ReadonlyMap<string, ChangeRule>
}) {
  const { node } = item
  const { replacementOrder, replacementPaths, replacementReason } = node ?? {}
  const ruleValues = node?.changeRuleValues
  const matches = (node?.changeRuleMatches ?? []).flatMap((id) => {
    const rule = changeRules?.get(id)
    return rule ? [{ ...rule, values: ruleValues && Object.hasOwn(ruleValues, id) ? ruleValues[id] : undefined }] : []
  })
  const unavailable = (node?.changeRuleUnavailable ?? []).flatMap((id) => {
    const rule = changeRules?.get(id)
    return rule ? [rule] : []
  })
  const relations = groupRelations(links)
  const rows: MetadataRow[] = [
    ['Stack', item.stack || '—'],
    ['Change', changeSummary(item, byId), undefined, node?.change && `change-${displayChange(node)}`],
  ]
  if (!node) rows.unshift(['Type', item.service?.name || 'Resource group'])
  if (replacementOrder) rows.push(['Replacement order', replacementOrderLabels[replacementOrder]])
  if (replacementReason) rows.push(['Replacement reason', replacementReasonLabels[replacementReason]])
  const renderRows = (edges: GraphEdge[], shared?: Endpoint) => (
    <RelationRows edges={edges} byId={byId} icons={icons} shared={shared} item={item} onEdges={onEdges} />
  )
  return (
    <>
      <InspectorMetadata rows={rows} />
      {!!matches.length && (
        <Box className="mb-2 border-b pb-2">
          <Text as="h3" className="mb-1 text-xs font-semibold">Matched change rules</Text>
          <List className="space-y-1">
            {matches.map(({ id, message, path, values }) => (
              <ListItem key={id}>
                <Text as="p" className="text-xs">{message}</Text>
                <code className="wrap-anywhere text-xs text-muted-foreground">{path.map((key) => JSON.stringify(key)).join(' → ')}</code>
                {values && (
                  <dl className="mt-1 grid grid-cols-[auto_minmax(0,1fr)] gap-x-2 gap-y-0.5 text-xs">
                    <dt className="text-muted-foreground">Before</dt>
                    <dd className="wrap-anywhere"><code>{values.before ?? 'Not set'}</code></dd>
                    <dt className="text-muted-foreground">After</dt>
                    <dd className="wrap-anywhere"><code>{values.after ?? 'Not set'}</code></dd>
                  </dl>
                )}
              </ListItem>
            ))}
          </List>
        </Box>
      )}
      {!!unavailable.length && (
        <Box className="mb-2 border-b pb-2">
          <Text as="h3" className="mb-1 text-xs font-semibold">Could not evaluate</Text>
          <List className="space-y-1">
            {unavailable.map(({ id, message, path }) => (
              <ListItem key={id}>
                <Text as="p" className="text-xs">{message}</Text>
                <code className="wrap-anywhere text-xs text-muted-foreground">{path.map((key) => JSON.stringify(key)).join(' → ')}</code>
              </ListItem>
            ))}
          </List>
        </Box>
      )}
      {replacementOrder === 'delete-before-create' && (
        <Text as="p" className={styles.note}>The resource may be unavailable between deletion and creation.</Text>
      )}
      {!!replacementPaths?.length && (
        <Box className="mb-2 border-b pb-2">
          <Text as="h3" className="mb-1 text-xs font-semibold">Attributes that forced replacement</Text>
          <List className="space-y-1">
            {replacementPaths.map((path) => (
              <ListItem key={path}><code className="wrap-anywhere text-xs">{path}</code></ListItem>
            ))}
          </List>
        </Box>
      )}
      <DetailSections type="multiple" defaultValue={relations.filter(({ kind }) => kind !== 'contains').map(({ kind }) => kind)}>
        {item.group && (
          <DetailSection value="members" title={`Resources in group (${item.members.size})`}>
            <Box>
              {[...item.members].sort().map((id) => {
                const resource = byId.get(id)!
                const status = displayChange(resource)
                const change = changeIndicators[status]
                return <DetailRow key={id} onClick={(event) => onResource(id, event.currentTarget)} title={`${resource.name} · ${resource.type}`}>
                  <Text className={styles.memberRow}>
                    <ServiceIcon icon={inspectorServiceIconSrc(serviceFor(resource), icons)} />
                    <Text className={`text-center change-${status}`} title={change.name}>
                      <span aria-hidden="true">{change.symbol}</span>
                      <span className="sr-only">{change.name}</span>
                    </Text>
                    <Text data-member-id={id} className={styles.rowName}>{resource.name}</Text>
                    <Text className={`${styles.rowCaption} max-w-24`}>{shortResourceType(resource)}</Text>
                    <Icon icon={ChevronRight} className="size-3.5 text-muted-foreground" />
                  </Text>
                </DetailRow>
              })}
            </Box>
          </DetailSection>
        )}
        {relations.map(({ kind, edges }) => (
          <DetailSection key={kind} value={kind} title={`${relationNames[kind]} (${edges.length})`}>
            <ConnectionGroups kind={kind} edges={edges} byId={byId} icons={icons}>
              {renderRows}
            </ConnectionGroups>
          </DetailSection>
        ))}
        {node && (
          <DetailSection value="technical" title="Technical details">
            <InspectorMetadata rows={[['Resource name', node.name], ['Resource type', node.type], ['Resource ID', node.id]]} />
          </DetailSection>
        )}
      </DetailSections>
    </>
  )
}

export function EndpointRow({ side, name, icon, title, onClick }: {
  side: 'from' | 'to'; name: string; icon: ReactNode; title?: string; onClick: MouseEventHandler<HTMLButtonElement>
}) {
  return (
    <ListItem>
      <DetailRow onClick={onClick} title={title ?? name}>
        <Text className="grid grid-cols-[2.75rem_1rem_minmax(0,1fr)_auto] items-center gap-1.5 [&_.service-icon]:size-4">
          <Text className={styles.rowCaption}>{side === 'from' ? 'Source' : 'Target'}</Text>
          {icon}
          <Text className={styles.rowName}>{name}</Text>
          <Icon icon={ChevronRight} className="size-3.5 text-muted-foreground" />
        </Text>
      </DetailRow>
    </ListItem>
  )
}

export function EdgeDetails({ onResource, byId, icons, edges }: ResourceDisplay & { edges: GraphEdge[]; onResource: OpenResource }) {
  const sections = groupRelations(edges)
  const states = [...new Set(edges.map((edge) => edge.state).filter((state) => state !== undefined))].sort().reverse()
  const evidenceCount = edges.reduce((sum, edge) => sum + edge.evidence.length, 0)
  const rows: MetadataRow[] = [['Evidence', countLabel(evidenceCount, 'evidence item')]]
  if (states.length) rows.push(['Topology', states.map((state) => topologyNames[state]).join(' · ')])
  const grouped = edges.length > 1
  const renderEntries = (entries: GraphEdge[], shared?: Endpoint) => (
    <ConnectionEntries edges={entries} byId={byId} icons={icons} shared={shared} showEndpoints={grouped} showTopology={states.length > 1} />
  )
  return (
    <>
      <InspectorMetadata rows={rows} />
      {edges.length === 1 && <List aria-label="Connection endpoints" className="mb-1">
        {(['from', 'to'] as const).map((side) => {
          const resource = byId.get(edges[0][side])!
          return (
            <EndpointRow key={side} side={side} name={resource.name} title={`${resource.name} · ${resource.type}`}
              icon={<ServiceIcon icon={inspectorServiceIconSrc(serviceFor(resource), icons)} />}
              onClick={(event) => onResource(resource.id, event.currentTarget)} />
          )
        })}
      </List>}
      <DetailSections type="multiple" defaultValue={sections.length === 1 ? [sections[0].kind] : []}>
        {sections.map(({ kind, edges }) => (
          <DetailSection key={kind} value={kind} title={`${relationNames[kind]} · ${countLabel(edges.length, 'connection')}`}>
            <Text as="p" className={styles.note}>
              {relationNotes[kind]}
            </Text>
            <ConnectionGroups kind={kind} edges={edges} byId={byId} icons={icons} groupDependencies={grouped}>
              {renderEntries}
            </ConnectionGroups>
          </DetailSection>
        ))}
        {edges.length === 1 && <DetailSection value="endpoints" title="Endpoint details">
          <InspectorMetadata rows={endpointRows(edges[0], byId, icons)} />
        </DetailSection>}
      </DetailSections>
    </>
  )
}

function InspectorMetadata({ rows }: Parameters<typeof Metadata>[0]) {
  return <Box className={styles.metadata}><Metadata rows={rows} /></Box>
}

export function DetailRow({
  children,
  onClick,
  title,
}: {
  children: ReactNode
  onClick: MouseEventHandler<HTMLButtonElement>
  title?: string
}) {
  return (
    <Button type="button" variant="ghost" onClick={onClick} title={title} className={`inspector-row ${styles.row}`}>
      {children}
    </Button>
  )
}

type ConnectionGroupsProps = {
  kind: EdgeKind
  edges: GraphEdge[]
  byId: ResourcesById
  icons: ServiceIcons
  groupDependencies?: boolean
  children: (edges: GraphEdge[], shared?: Endpoint) => ReactNode
}

function ConnectionGroups({ kind, groupDependencies = true, ...props }: ConnectionGroupsProps) {
  if (kind === 'depends_on' && groupDependencies) return <DependencyGroups {...props} />
  if (kind === 'triggers' || kind === 'connects_to') return <RelationGroups {...props} />
  return props.children(props.edges)
}

function DependencyGroups({ edges, byId, icons, children }: {
  edges: GraphEdge[]
  byId: ResourcesById
  icons: ServiceIcons
  children: (edges: GraphEdge[]) => ReactNode
}) {
  const groups = groupDependenciesByService(edges, byId)
  return (
    <DetailSections type="multiple">
      {groups.map(({ key, from, to, edges }) => (
        <DetailSection key={key} value={key} title={
          <Text className={styles.dependencyTitle}>
            <ServiceIcon icon={inspectorServiceIconSrc(from, icons)} /><span className="truncate" title={from.name}>{from.name}</span>
            <Icon icon={ArrowRight} className="size-3 shrink-0 text-muted-foreground" />
            <Text className="sr-only"> to </Text>
            <ServiceIcon icon={inspectorServiceIconSrc(to, icons)} /><span className="truncate" title={to.name}>{to.name}</span>
            <Text className="shrink-0 text-muted-foreground" title={countLabel(edges.length, 'connection')}>{edges.length}</Text>
          </Text>
        }>
          {children(edges)}
        </DetailSection>
      ))}
    </DetailSections>
  )
}

function RelationGroups({ edges, byId, icons, children }: {
  edges: GraphEdge[]
  byId: ResourcesById
  icons: ServiceIcons
  children: (edges: GraphEdge[], shared?: Endpoint) => ReactNode
}) {
  const { shared, singles } = groupBySharedEndpoint(edges)
  if (!shared.length) return children(singles)

  return (
    <Box className="space-y-2">
      <DetailSections type="multiple">
        {shared.map(({ key, endpoint, id, edges }) => {
          const resource = byId.get(id)!
          return (
            <DetailSection key={key} value={key} title={
              <Text className={styles.relationEndpoint}>
                <ServiceIcon icon={inspectorServiceIconSrc(serviceFor(resource), icons)} />
                <Text className={styles.rowName} title={resource.name}>{resource.name}</Text>
                <Text className="ml-auto shrink-0 text-[11px] text-muted-foreground">
                  {endpoint === 'from' ? 'Source' : 'Target'} · {edges.length}
                </Text>
              </Text>
            }>
              {children(edges, endpoint)}
            </DetailSection>
          )
        })}
      </DetailSections>
      {singles.length > 0 && children(singles)}
    </Box>
  )
}

type RelationList = ResourceDisplay & { edges: GraphEdge[]; shared?: Endpoint }

function RelationRows({ edges, byId, icons, shared, item, onEdges }: RelationList & {
  item: HierarchyItem
  onEdges: OpenRelation
}) {
  return (
    <Box>
      {edges.map((edge) => {
        const descriptions = flowDescriptions([edge]).map(({ label }) => label).join(' · ')
        const summary = countLabel(edge.evidence.length, 'evidence item') +
          (item.group && item.members.has(edge.from) && item.members.has(edge.to) ? ' · within group' : '')
        return (
          <DetailRow key={JSON.stringify([edge.from, edge.to, edge.state])} onClick={(event) => onEdges(edge, event.currentTarget)}
            title={`${byId.get(edge.from)!.name} → ${byId.get(edge.to)!.name} · ${descriptions ? descriptions + ' · ' : ''}${summary}`}>
            <Text className="flex min-w-0 items-center justify-between gap-1.5">
              <RelationEndpoints edge={edge} byId={byId} icons={icons} shared={shared} />
              <Icon icon={ChevronRight} className="size-3.5 shrink-0 text-muted-foreground" />
            </Text>
            {descriptions && <Text className={styles.rowCaption}>{descriptions}</Text>}
            <Text className="sr-only">{summary}</Text>
          </DetailRow>
        )
      })}
    </Box>
  )
}

function RelationEndpoints({ edge, byId, icons, shared }: {
  edge: GraphEdge
  byId: ResourcesById
  icons: ServiceIcons
  shared?: Endpoint
}) {
  const endpoint = (side: Endpoint) => {
    const resource = byId.get(edge[side])!
    return (
      <Text className={styles.relationEndpoint}>
        <ServiceIcon icon={inspectorServiceIconSrc(serviceFor(resource), icons)} />
        <Text className={styles.rowName} title={resource.name}>{resource.name}</Text>
      </Text>
    )
  }

  if (shared) return endpoint(shared === 'from' ? 'to' : 'from')

  return (
    <Text className="grid min-w-0 flex-1 grid-cols-[minmax(0,1fr)_auto_minmax(0,1fr)] items-center gap-1.5">
      {endpoint('from')}
      <Icon icon={ArrowRight} className="size-3 text-muted-foreground" />
      <Text className="sr-only"> to </Text>
      {endpoint('to')}
    </Text>
  )
}

function ConnectionEntries({ edges, byId, icons, shared, showEndpoints, showTopology }: RelationList & {
  showEndpoints: boolean
  showTopology: boolean
}) {
  return (
    <Box>
      {edges.map((edge) => {
        const topology = showTopology && edge.state && topologyNames[edge.state]
        const evidence = groupEvidence(edge.evidence, byId)
        return (
          <Box key={JSON.stringify([edge.from, edge.to, edge.state])} className={styles.connection}>
            {showEndpoints && (
              <>
                <Text as="h3" className={styles.connectionTitle}>
                  <RelationEndpoints edge={edge} byId={byId} icons={icons} shared={shared} />
                </Text>
                <InspectorMetadata rows={endpointRows(edge, byId, icons)} />
              </>
            )}
            {topology && <Text as="p" className={styles.note}>{topology}</Text>}
            {evidence.length ? <Evidence groups={evidence} /> : <Text as="p" className={styles.note}>No evidence recorded.</Text>}
          </Box>
        )
      })}
    </Box>
  )
}

type EvidenceGroup = {
  key: string
  label?: string
  details?: string
  entries: { source: string; resource?: string; property: string }[]
}

const endpointRows = ({ from, to }: GraphEdge, byId: ResourcesById, icons: ServiceIcons): MetadataRow[] =>
  [
    ['Source', from],
    ['Target', to],
  ].map(([label, id]) => {
    const resource = byId.get(id)!
    const { name, stack, type } = resource
    return [label, `${name} · ${stack || 'No stack'} · ${type} · ${changeLabels[displayChange(resource)]}`, inspectorServiceIconSrc(serviceFor(resource), icons)]
  })

const groupEvidence = (evidence: EdgeEvidence[], byId: ResourcesById) => {
  const groups = new Map<string, EvidenceGroup>()
  for (const proof of evidence) {
    const key = JSON.stringify([proof.label || '', proof.details || ''])
    if (!groups.has(key)) groups.set(key, { key, label: proof.label, details: proof.details, entries: [] })
    groups.get(key)!.entries.push({
      source: proof.source,
      resource: proof.resource && (byId.get(proof.resource)?.name || proof.resource),
      property: proof.property || proof.source,
    })
  }
  return [...groups.values()]
}

function Evidence({ groups }: { groups: EvidenceGroup[] }) {
  return groups.map(({ key, label, details, entries }) => (
    <Box key={key} className={styles.evidenceGroup}>
      {label && <Text as="h4" className="font-semibold">{label}</Text>}
      {details && <Text as="p" className={styles.evidenceDetails}>{details}</Text>}
      {label || details ? (
        <details data-motion-details>
          <summary className="cursor-pointer rounded-sm py-1 text-muted-foreground hover:bg-accent">
            Technical evidence ({entries.length})
          </summary>
          <EvidenceEntries entries={entries} />
        </details>
      ) : <EvidenceEntries entries={entries} />}
    </Box>
  ))
}

function EvidenceEntries({ entries }: Pick<EvidenceGroup, 'entries'>) {
  return (
    <List className="space-y-1 border-l pl-2">
      {entries.map(({ source, resource, property }, index) => (
        <ListItem key={index}>
          <Text as="code" className={styles.evidenceProperty}>{property}</Text>
          <Text className="text-[11px] text-muted-foreground">{source}{resource && ` · Configured by ${resource}`}</Text>
        </ListItem>
      ))}
    </List>
  )
}
