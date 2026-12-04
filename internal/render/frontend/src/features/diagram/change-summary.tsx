import { ChevronDown, ChevronRight, ChevronsDownUp, ChevronsUpDown, Layers } from 'lucide-react'
import { Accordion as AccordionPrimitive } from 'radix-ui'
import { memo, useMemo, useState } from 'react'
import { ServiceIcon } from '../../components/service-icon'
import { serviceFor } from '../../lib/graph-projection'
import type { Change, Resource, Service, ServiceIcons } from '../../lib/graph.types'
import { changesByStatus, countLabel, serviceIconSrc, shortResourceType } from '../../lib/graph-view'
import { Accordion } from '../../ui/accordion'
import { Button } from '../../ui/button'
import { Icon } from '../../ui/icon'

type ChangedResource = Resource & { change: Change }

const operations = {
  create: { symbol: '+', name: 'Create' },
  update: { symbol: '~', name: 'Update' },
  delete: { symbol: '−', name: 'Delete' },
  replace: { symbol: '±', name: 'Replace' },
  unchanged: { symbol: '=', name: 'Unchanged' },
} satisfies Record<Change, { symbol: string; name: string }>

const focus = 'focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring'

function Operation({ change, count }: { change: Change; count?: number }) {
  const { symbol, name } = operations[change]
  const label = count === undefined ? name : `${name} ${countLabel(count, 'resource')}`
  return (
    <span className={`shrink-0 text-center font-medium change-${change}`} title={label}>
      <span aria-hidden="true">{symbol}{count}</span>
      <span className="sr-only">{label}</span>
    </span>
  )
}

const ResourceRow = memo(function ResourceRow({ resource, showStack, available, selected, onHover, onResource }: {
  resource: ChangedResource
  showStack: boolean
  available: boolean
  selected: boolean
  onHover: (id: string | undefined) => void
  onResource: (id: string) => void
}) {
  const { id, name, type, stack, change } = resource
  const label = showStack ? `${name} · ${stack || 'No stack'}` : name
  return (
    <li>
      <Button unstyled type="button" data-change-resource={id} disabled={!available}
        aria-haspopup={available ? 'dialog' : undefined} aria-pressed={selected}
        className={`grid h-7 w-full min-w-0 grid-cols-[0.75rem_minmax(0,1fr)_auto] items-center gap-1.5 pl-7 pr-3.5 text-left enabled:cursor-pointer enabled:hover:bg-accent/70 aria-pressed:bg-accent disabled:opacity-60 ${focus}`}
        onPointerEnter={() => onHover(available ? id : undefined)}
        onPointerLeave={() => onHover(undefined)}
        onClick={() => onResource(id)}
      >
        <Operation change={change} />
        <span className="truncate font-medium text-foreground" title={label}>{name}</span>
        {showStack && <span className="sr-only">{stack || 'No stack'}</span>}
        <span className="max-w-20 truncate text-right text-[11px] text-muted-foreground" title={type}>
          {shortResourceType(resource)}
        </span>
      </Button>
    </li>
  )
})

export function ChangeSummary({ resources, icons, available, selected, onHover, onResource }: {
  resources: Resource[]
  icons: ServiceIcons
  available: ReadonlyMap<string, unknown>
  selected?: string
  onHover: (id: string | undefined) => void
  onResource: (id: string) => void
}) {
  const [open, setOpen] = useState(false)
  const [collapsedGroups, setCollapsedGroups] = useState<ReadonlySet<string>>(new Set())
  const { counts, groups, stacks } = useMemo(() => {
    const groups = new Map<string, { service: Service; resources: ChangedResource[] }>()
    const stacks = new Set<string>()
    for (const resource of resources) {
      const { change } = resource
      if (!change || change === 'unchanged') continue
      const service = serviceFor(resource)
      if (!groups.has(service.id)) groups.set(service.id, { service, resources: [] })
      groups.get(service.id)!.resources.push({ ...resource, change })
      stacks.add(resource.stack || 'No stack')
    }
    return {
      counts: changesByStatus(resources),
      groups: [...groups.values()].sort((a, b) => a.service.name.localeCompare(b.service.name)),
      stacks: [...stacks],
    }
  }, [resources])

  if (!groups.length) return null

  const groupIds = groups.map(({ service }) => service.id)
  const expandedGroups = groupIds.filter((id) => !collapsedGroups.has(id))
  const anyExpanded = expandedGroups.length > 0
  const stackLabel = stacks.length > 1 ? countLabel(stacks.length, 'stack') : stacks[0].replaceAll('/', ' / ')

  return (
    <section id="change-summary" aria-label="Resource changes"
      className="absolute top-3 left-3 z-10 flex max-h-[min(30rem,75%)] w-80 max-w-[calc(100%-1.5rem)] cursor-auto touch-auto flex-col overflow-hidden rounded-sm border bg-card text-xs text-muted-foreground tabular-nums max-sm:max-h-[min(24rem,70%)]">
      <Button unstyled type="button" aria-expanded={open} aria-controls="change-summary-content"
        className={`flex h-9 w-full shrink-0 cursor-pointer items-center gap-2 px-2.5 text-left hover:bg-accent/70 ${focus}`}
        onClick={() => { setOpen(!open); onHover(undefined) }}
      >
        <span className="min-w-0 flex-1 truncate font-semibold text-foreground">Resource changes</span>
        {(Object.keys(operations) as Change[]).map((change) => {
          const count = counts.get(change)
          return count && change !== 'unchanged' ? <Operation key={change} change={change} count={count} /> : null
        })}
        <Icon icon={ChevronDown} className={`size-3.5 shrink-0 ${open ? 'rotate-180' : ''}`} />
      </Button>
      <div id="change-summary-content" className={open ? 'flex min-h-0 flex-1 flex-col' : 'hidden'}>
        <div className="flex h-8 shrink-0 items-center gap-2 border-y px-2.5">
          <Icon icon={Layers} className="size-3.5 shrink-0" />
          <span className="min-w-0 flex-1 truncate" title={stacks.join(', ')}>{stackLabel}</span>
          <span className="shrink-0">All resources</span>
          <Button unstyled type="button"
            aria-label={anyExpanded ? 'Collapse all service groups' : 'Expand all service groups'}
            title={anyExpanded ? 'Collapse all service groups' : 'Expand all service groups'}
            className={`grid size-6 shrink-0 cursor-pointer place-items-center rounded-sm hover:bg-accent ${focus}`}
            onClick={() => { setCollapsedGroups(new Set(anyExpanded ? groupIds : [])); onHover(undefined) }}
          >
            <Icon icon={anyExpanded ? ChevronsDownUp : ChevronsUpDown} className="size-3.5" />
          </Button>
        </div>
        <Accordion type="multiple" value={expandedGroups}
          className="min-h-0 flex-1 overflow-x-hidden overflow-y-auto overscroll-contain [scrollbar-gutter:stable]"
          onValueChange={(ids) => { setCollapsedGroups(new Set(groupIds.filter((id) => !ids.includes(id)))); onHover(undefined) }}
        >
          {groups.map(({ service, resources }) => (
            <AccordionPrimitive.Item key={service.id} value={service.id}>
              <AccordionPrimitive.Header>
                <AccordionPrimitive.Trigger
                  className={`group flex h-9 w-full cursor-pointer items-center gap-2 bg-muted/50 pl-2 pr-3.5 text-left hover:bg-accent/70 ${focus}`}
                >
                  <Icon icon={ChevronRight} className="size-3.5 shrink-0 group-data-[state=open]:rotate-90" />
                  <span className="grid size-4 shrink-0 place-items-center [&>*]:size-4">
                    <ServiceIcon icon={serviceIconSrc(service, icons)} />
                  </span>
                  <span className="min-w-0 flex-1 truncate font-semibold text-foreground" title={service.name}>{service.name}</span>
                  <span className="shrink-0">
                    <span aria-hidden="true">{resources.length}</span>
                    <span className="sr-only">{countLabel(resources.length, 'resource')}</span>
                  </span>
                </AccordionPrimitive.Trigger>
              </AccordionPrimitive.Header>
              <AccordionPrimitive.Content>
                <ul>
                  {resources.map((resource) => (
                    <ResourceRow key={resource.id} resource={resource} showStack={stacks.length > 1}
                      available={available.has(resource.id)} selected={selected === resource.id}
                      onHover={onHover} onResource={onResource} />
                  ))}
                </ul>
              </AccordionPrimitive.Content>
            </AccordionPrimitive.Item>
          ))}
        </Accordion>
      </div>
    </section>
  )
}
