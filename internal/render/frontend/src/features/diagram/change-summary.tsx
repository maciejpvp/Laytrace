import { ChevronDown, ChevronRight, ChevronsDownUp, ChevronsUpDown, CircleHelp, Flag, Layers, TriangleAlert } from 'lucide-react'
import { Accordion as AccordionPrimitive } from 'radix-ui'
import { memo, useMemo, useState } from 'react'
import { ServiceIcon } from '../../components/service-icon'
import { dependencyCycles, serviceFor } from '../../lib/graph-projection'
import type { Change, ChangeRule, ChangeRuleReport, GraphEdge, Resource, Service, ServiceIcons } from '../../lib/graph.types'
import { changeIndicators, changesByStatus, countLabel, displayChange, filterResourceChanges, replacementOrderLabels, serviceIconSrc, shortResourceType, type DisplayChange } from '../../lib/graph-view'
import { cn } from '../../lib/utils'
import { Accordion } from '../../ui/accordion'
import { Button } from '../../ui/button'
import { Icon } from '../../ui/icon'
import { ChangeRuleFilter } from './change-rule-filter'

type ChangedResource = Resource & { change: Change }

const focus = 'focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring'

function Operation({ change, count }: { change: DisplayChange; count?: number }) {
  const { symbol, name } = changeIndicators[change]
  const label = count === undefined ? name : `${name} ${countLabel(count, 'resource')}`
  return (
    <span className={`shrink-0 text-center font-medium change-${change}`} title={label}>
      <span aria-hidden="true">{symbol}{count}</span>
      <span className="sr-only">{label}</span>
    </span>
  )
}

function RuleIndicator({ names, unavailable, compact }: { names: string[]; unavailable?: boolean; compact: boolean }) {
  const status = unavailable ? 'Could not evaluate' : 'Matched rules'
  const showName = names.length === 1 && !compact
  const label = showName ? names[0] : unavailable ? `${names.length} could not evaluate` : countLabel(names.length, 'matching rule')
  return (
    <span className="flex min-w-0 items-center gap-1 text-[11px] text-muted-foreground" title={`${status}: ${names.join(', ')}`}>
      <Icon icon={unavailable ? CircleHelp : Flag} className="size-3 shrink-0" />
      <span className="truncate">{label}</span>
      {showName && unavailable && <span className="shrink-0">· Could not evaluate</span>}
      {!unavailable && <span className="sr-only"> · Matched</span>}
    </span>
  )
}

const ResourceRow = memo(function ResourceRow({ resource, rules, showStack, available, selected, onHover, onResource }: {
  resource: ChangedResource
  rules: ReadonlyMap<string, ChangeRule>
  showStack: boolean
  available: boolean
  selected: boolean
  onHover: (id: string | undefined) => void
  onResource: (id: string) => void
}) {
  const { id, name, type, stack, replacementOrder } = resource
  const label = showStack ? `${name} · ${stack || 'No stack'}` : name
  const ruleNames = (ids?: string[]) => (ids ?? []).flatMap((ruleId) => rules.get(ruleId)?.message ?? [])
  const matched = ruleNames(resource.changeRuleMatches)
  const unavailable = ruleNames(resource.changeRuleUnavailable)
  const hasResults = matched.length > 0 || unavailable.length > 0
  const both = matched.length > 0 && unavailable.length > 0
  return (
    <li>
      <Button unstyled type="button" data-change-resource={id} disabled={!available}
        aria-haspopup={available ? 'dialog' : undefined} aria-pressed={selected}
        className={cn(
          'grid w-full min-w-0 grid-cols-[0.75rem_minmax(0,1fr)_auto] items-center gap-1.5 pl-7 pr-3.5 text-left enabled:cursor-pointer enabled:hover:bg-accent/70 aria-pressed:bg-accent disabled:opacity-60',
          hasResults ? 'min-h-7 py-1' : 'h-7', focus,
        )}
        onPointerEnter={() => onHover(available ? id : undefined)}
        onPointerLeave={() => onHover(undefined)}
        onClick={() => onResource(id)}
      >
        <Operation change={displayChange(resource)} />
        <span className="min-w-0">
          <span className="block truncate font-medium text-foreground" title={label}>{name}</span>
          {showStack && <span className="sr-only">{stack || 'No stack'}</span>}
          {hasResults && (
            <span className="flex min-w-0 gap-2">
              {!!matched.length && <RuleIndicator names={matched} compact={both} />}
              {!!unavailable.length && <RuleIndicator names={unavailable} unavailable compact={both} />}
            </span>
          )}
        </span>
        <span className={`text-right text-[11px] ${replacementOrder ? 'whitespace-nowrap' : 'max-w-20 truncate'} ${replacementOrder === 'delete-before-create' ? 'font-semibold text-foreground' : 'text-muted-foreground'}`} title={type}>
          {replacementOrder ? replacementOrderLabels[replacementOrder] : shortResourceType(resource)}
        </span>
      </Button>
    </li>
  )
})

export function ChangeSummary({ components, resources, edges, changeRules, icons, available, selected, onHover, onResource }: {
  components?: boolean
  resources: Resource[]
  edges: GraphEdge[]
  changeRules?: ChangeRuleReport
  icons: ServiceIcons
  available: ReadonlyMap<string, unknown>
  selected?: string
  onHover: (id: string | undefined) => void
  onResource: (id: string) => void
}) {
  const [open, setOpen] = useState(false)
  const [appliedRules, setAppliedRules] = useState<ReadonlySet<string>>(new Set())
  const [collapsedGroups, setCollapsedGroups] = useState<ReadonlySet<string>>(new Set())
  const ruleDefinitions = useMemo(() => new Map(changeRules?.rules.map((rule) => [rule.id, rule])), [changeRules])
  const cyclic = useMemo(() => {
    const ids = dependencyCycles(edges)
    return resources.filter(({ id }) => ids.has(id))
  }, [resources, edges])
  const changedResources = useMemo(() => filterResourceChanges(resources), [resources])
  const matchesByRule = useMemo(() => {
    const matchesByRule = new Map<string, number>()
    for (const { changeRuleMatches } of changedResources) {
      if (!changeRuleMatches?.length) continue
      for (const id of new Set(changeRuleMatches)) matchesByRule.set(id, (matchesByRule.get(id) ?? 0) + 1)
    }
    return matchesByRule
  }, [changedResources])
  const { groups, stacks, counts, flagged, visibleCount } = useMemo(() => {
    const visible = appliedRules.size ? filterResourceChanges(changedResources, appliedRules) : changedResources
    const groups = new Map<string, { service: Service; resources: ChangedResource[] }>()
    const stacks = new Set<string>()
    let flagged = 0
    for (const resource of visible) {
      const service = serviceFor(resource)
      if (!groups.has(service.id)) groups.set(service.id, { service, resources: [] })
      groups.get(service.id)!.resources.push(resource)
      stacks.add(resource.stack || 'No stack')
      if (resource.changeRuleMatches?.length) flagged++
    }
    return {
      groups: [...groups.values()].sort((a, b) => a.service.name.localeCompare(b.service.name)),
      stacks: [...stacks],
      counts: changesByStatus(visible),
      flagged,
      visibleCount: visible.length,
    }
  }, [changedResources, appliedRules])

  if (!groups.length && !changeRules && !cyclic.length) return null

  const heading = components ? 'Component changes' : 'Resource changes'
  const groupIds = groups.map(({ service }) => service.id)
  const expandedGroups = groupIds.filter((id) => !collapsedGroups.has(id))
  const anyExpanded = expandedGroups.length > 0
  const stackLabel = stacks.length > 1 ? countLabel(stacks.length, 'stack') : stacks[0]?.replaceAll('/', ' / ')
  const incomplete = changeRules?.rules.some(({ id, unavailable }) => appliedRules.has(id) && unavailable)
  const setExpandedGroups = (ids: string[]) => {
    setCollapsedGroups((previous) => {
      const next = new Set(previous)
      const expanded = new Set(ids)
      for (const id of groupIds) {
        if (expanded.has(id)) next.delete(id)
        else next.add(id)
      }
      return next
    })
    onHover(undefined)
  }

  return (
    <section id="change-summary" aria-label={heading}
      className="absolute top-3 left-3 z-10 flex max-h-[min(30rem,75%)] w-80 max-w-[calc(100%-1.5rem)] cursor-auto touch-auto flex-col overflow-hidden rounded-sm border bg-card text-xs text-muted-foreground tabular-nums max-sm:max-h-[min(24rem,70%)]">
      <Button unstyled type="button" aria-expanded={open} aria-controls="change-summary-content"
        className={`flex h-9 w-full shrink-0 cursor-pointer items-center gap-2 px-2.5 text-left hover:bg-accent/70 ${focus}`}
        onClick={() => { setOpen(!open); onHover(undefined) }}
      >
        <span className="min-w-0 flex-1 truncate font-semibold text-foreground">{heading}</span>
        {cyclic.length > 0 && (
          <span className="flex items-center gap-1 text-cost-warning">
            <Icon icon={TriangleAlert} className="size-3.5" />{cyclic.length} in cycles
          </span>
        )}
        {changeRules && <span className="shrink-0">{flagged} flagged</span>}
        {(Object.keys(changeIndicators) as DisplayChange[]).map((change) => {
          const count = counts.get(change)
          return count && change !== 'unchanged' ? <Operation key={change} change={change} count={count} /> : null
        })}
        <Icon icon={ChevronDown} className={`size-3.5 shrink-0 ${open ? 'rotate-180' : ''}`} />
      </Button>
      <div id="change-summary-content" className={open ? 'min-h-0 flex-1 overflow-x-hidden overflow-y-auto overscroll-contain [scrollbar-gutter:stable]' : 'hidden'}>
        {open && cyclic.length > 0 && (
          <section aria-label="Deployment dependency cycles" className="border-t px-2.5 py-2">
            <p className="font-semibold text-cost-warning">Review circular deployment dependencies</p>
            {cyclic.map(({ id, name, stack, type }) => (
              <Button key={id} type="button" unstyled disabled={!available.has(id)}
                className={`block w-full truncate py-1 text-left enabled:cursor-pointer hover:underline ${focus}`}
                title={[stack, type, name].filter(Boolean).join(' · ')}
                onClick={() => onResource(id)}>{name} · {stack || type}</Button>
            ))}
          </section>
        )}
        {open && changeRules && (
          <ChangeRuleFilter report={changeRules} matches={matchesByRule} applied={appliedRules}
            visibleCount={visibleCount} onApply={(rules) => { setAppliedRules(rules); onHover(undefined) }} />
        )}
        {!groups.length && (
          <p role="status" className="px-2.5 py-2">
            {appliedRules.size
              ? incomplete ? 'No verified matches' : 'No resources match the selected rules'
              : 'No resource changes'}
          </p>
        )}
        {components ? <ul className="border-t py-1">
          {changedResources.map(resource => <ResourceRow key={resource.id} resource={resource} rules={ruleDefinitions}
            showStack={false} available={available.has(resource.id)} selected={selected === resource.id}
            onHover={onHover} onResource={id => { setOpen(false); onResource(id) }} />)}
        </ul> : !!groups.length && (
          <>
            <div className="flex h-8 shrink-0 items-center gap-2 border-y px-2.5">
              <Icon icon={Layers} className="size-3.5 shrink-0" />
              <span className="min-w-0 flex-1 truncate" title={stacks.join(', ')}>{stackLabel}</span>
              {!appliedRules.size && <span className="shrink-0">{changeRules ? countLabel(visibleCount, 'resource') : 'All resources'}</span>}
              <Button unstyled type="button"
                aria-label={anyExpanded ? 'Collapse all service groups' : 'Expand all service groups'}
                title={anyExpanded ? 'Collapse all service groups' : 'Expand all service groups'}
                className={`grid size-6 shrink-0 cursor-pointer place-items-center rounded-sm hover:bg-accent ${focus}`}
                onClick={() => setExpandedGroups(anyExpanded ? [] : groupIds)}
              >
                <Icon icon={anyExpanded ? ChevronsDownUp : ChevronsUpDown} className="size-3.5" />
              </Button>
            </div>
            <Accordion type="multiple" value={expandedGroups} onValueChange={setExpandedGroups}>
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
                        <ResourceRow key={resource.id} resource={resource} rules={ruleDefinitions} showStack={stacks.length > 1}
                          available={available.has(resource.id)} selected={selected === resource.id}
                          onHover={onHover} onResource={onResource} />
                      ))}
                    </ul>
                  </AccordionPrimitive.Content>
                </AccordionPrimitive.Item>
              ))}
            </Accordion>
          </>
        )}
      </div>
    </section>
  )
}
