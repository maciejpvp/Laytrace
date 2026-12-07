import { ArrowRight, ChevronRight } from 'lucide-react'
import type { MouseEventHandler, ReactNode } from 'react'
import { DetailSection, DetailSections, Metadata } from '../../components/detail-sections'
import { ServiceIcon } from '../../components/service-icon'
import { serviceFor } from '../../lib/graph-projection'
import { changeIndicators, countLabel, replacementOrderLabels, shortResourceType } from '../../lib/graph-view'
import type { EdgeKind, GraphEdge, ResourcesById, ServiceIcons } from '../../lib/graph.types'
import { Box } from '../../ui/box'
import { Button } from '../../ui/button'
import { Icon } from '../../ui/icon'
import { List } from '../../ui/list'
import { ListItem } from '../../ui/list-item'
import { Text } from '../../ui/text'
import type { EdgeDetailsProps, EvidenceGroup, ResourceDetailsOptions } from './describe-details'
import { describeEdges, describeResource, inspectorServiceIconSrc } from './describe-details'
import { type Endpoint, groupBySharedEndpoint, groupDependenciesByService } from './relation-groups'
import type { OpenResource } from './use-inspector'

const replacementReasonLabels = {
  tainted: 'Resource was tainted',
  requested: 'Replacement was requested',
  triggered: 'Triggered by a change to another resource',
}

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

export function ResourceDetails({ icons, ...props }: ResourceDetailsOptions & { icons: ServiceIcons }) {
  const { byId } = props
  const { rows, technical, resourceGroup, relations, toRow } = describeResource(props)
  const { replacementOrder, replacementPaths, replacementReason } = props.item.node ?? {}
  if (replacementOrder) rows.push(['Replacement order', replacementOrderLabels[replacementOrder]])
  if (replacementReason) rows.push(['Replacement reason', replacementReasonLabels[replacementReason]])
  const renderRows = (edges: GraphEdge[], shared?: Endpoint) => (
    <RelationRows edges={edges} byId={byId} icons={icons} shared={shared} toRow={toRow} />
  )
  return (
    <>
      <InspectorMetadata rows={rows} />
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
        {resourceGroup && (
          <DetailSection value="members" title={resourceGroup.title}>
            <Box>
              {resourceGroup.entries.map(({ id, resource, onClick }) => (
                <DetailRow key={id} onClick={onClick} title={`${resource.name} · ${resource.type}`}>
                  <Text className={styles.memberRow}>
                    <ServiceIcon icon={inspectorServiceIconSrc(serviceFor(resource), icons)} />
                    <Text className={`text-center change-${resource.change ?? 'unchanged'}`} title={changeIndicators[resource.change ?? 'unchanged'].name}>
                      <span aria-hidden="true">{changeIndicators[resource.change ?? 'unchanged'].symbol}</span>
                      <span className="sr-only">{changeIndicators[resource.change ?? 'unchanged'].name}</span>
                    </Text>
                    <Text data-member-id={id} className={styles.rowName}>{resource.name}</Text>
                    <Text className={`${styles.rowCaption} max-w-24`}>{shortResourceType(resource)}</Text>
                    <Icon icon={ChevronRight} className="size-3.5 text-muted-foreground" />
                  </Text>
                </DetailRow>
              ))}
            </Box>
          </DetailSection>
        )}
        {relations.map(({ kind, title, edges }) => (
          <DetailSection key={kind} value={kind} title={title}>
            <ConnectionGroups kind={kind} edges={edges} byId={byId} icons={icons}>
              {renderRows}
            </ConnectionGroups>
          </DetailSection>
        ))}
        {!!technical.length && (
          <DetailSection value="technical" title="Technical details">
            <InspectorMetadata rows={technical} />
          </DetailSection>
        )}
      </DetailSections>
    </>
  )
}

export function EdgeDetails({ onResource, ...props }: EdgeDetailsProps & { onResource: OpenResource }) {
  const { byId, icons, edges } = props
  const { rows, endpoints, sections, toEntry, defaultSections } = describeEdges(props)
  const renderEntries = (edges: GraphEdge[], shared?: Endpoint) => (
    <ConnectionEntries edges={edges} byId={byId} icons={icons} shared={shared} toEntry={toEntry} />
  )
  return (
    <>
      <InspectorMetadata rows={rows} />
      {edges.length === 1 && <List aria-label="Connection endpoints" className="mb-1">
        {(['from', 'to'] as const).map((side) => {
          const resource = byId.get(edges[0][side])!
          return (
            <ListItem key={side}>
              <DetailRow onClick={(event) => onResource(resource.id, event.currentTarget)} title={`${resource.name} · ${resource.type}`}>
                <Text className="grid grid-cols-[2.75rem_1rem_minmax(0,1fr)_auto] items-center gap-1.5 [&_.service-icon]:size-4">
                  <Text className={styles.rowCaption}>{side === 'from' ? 'Source' : 'Target'}</Text>
                  <ServiceIcon icon={inspectorServiceIconSrc(serviceFor(resource), icons)} />
                  <Text className={styles.rowName}>{resource.name}</Text>
                  <Icon icon={ChevronRight} className="size-3.5 text-muted-foreground" />
                </Text>
              </DetailRow>
            </ListItem>
          )
        })}
      </List>}
      <DetailSections type="multiple" defaultValue={defaultSections}>
        {sections.map(({ kind, title, note, edges }) => (
          <DetailSection key={kind} value={kind} title={title}>
            <Text as="p" className={styles.note}>
              {note}
            </Text>
            <ConnectionGroups kind={kind} edges={edges} byId={byId} icons={icons} groupDependencies={props.edges.length > 1}>
              {renderEntries}
            </ConnectionGroups>
          </DetailSection>
        ))}
        {!!endpoints.length && <DetailSection value="endpoints" title="Endpoint details">
          <InspectorMetadata rows={endpoints} />
        </DetailSection>}
      </DetailSections>
    </>
  )
}

function InspectorMetadata({ rows }: Parameters<typeof Metadata>[0]) {
  return <Box className={styles.metadata}><Metadata rows={rows} /></Box>
}

function DetailRow({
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

function RelationRows({ edges, byId, icons, shared, toRow }: {
  edges: GraphEdge[]
  byId: ResourcesById
  icons: ServiceIcons
  shared?: Endpoint
  toRow: ReturnType<typeof describeResource>['toRow']
}) {
  return (
    <Box>
      {edges.map((edge) => {
        const { descriptions, summary, onClick } = toRow(edge)
        return (
          <DetailRow key={JSON.stringify([edge.from, edge.to, edge.state])} onClick={onClick}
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

function ConnectionEntries({ edges, byId, icons, shared, toEntry }: {
  edges: GraphEdge[]
  byId: ResourcesById
  icons: ServiceIcons
  shared?: Endpoint
  toEntry: ReturnType<typeof describeEdges>['toEntry']
}) {
  return (
    <Box>
      {edges.map((edge) => {
        const { endpoints, topology, evidence } = toEntry(edge)
        return (
          <Box key={JSON.stringify([edge.from, edge.to, edge.state])} className={styles.connection}>
            {endpoints.length > 0 && (
              <>
                <Text as="h3" className={styles.connectionTitle}>
                  <RelationEndpoints edge={edge} byId={byId} icons={icons} shared={shared} />
                </Text>
                <InspectorMetadata rows={endpoints} />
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
