import type { Change, ChangeRule, HierarchyItem, ProjectedItem, ReplacementOrder, Resource, ResourcesById, Service, ServiceIcons } from './graph.types'

export const relationNames = {
  triggers: 'Events / invocations',
  connects_to: 'Configuration references',
  depends_on: 'Deployment dependencies',
  contains: 'Component hierarchy',
}

export const changeLabels = {
  create: '+ create',
  update: '~ update',
  delete: '− delete',
  replace: '↻ replace',
  unchanged: 'unchanged',
}

export function changeRuleBorder(matches: readonly string[] | undefined, rules: ReadonlyMap<string, ChangeRule> | undefined) {
  for (const id of matches ?? []) {
    const color = rules?.get(id)?.color
    if (color) return color
  }
}

export function filterResourceChanges(resources: readonly Resource[], rules?: ReadonlySet<string>) {
  return resources.filter((resource): resource is Resource & { change: Change } =>
    !!resource.change && resource.change !== 'unchanged' &&
    (!rules?.size || resource.changeRuleMatches?.some((id) => rules.has(id)) === true),
  )
}

export const changeIndicators = {
  create: { symbol: '+', name: 'Create' },
  update: { symbol: '~', name: 'Update' },
  delete: { symbol: '−', name: 'Delete' },
  replace: { symbol: '±', name: 'Replace' },
  unchanged: { symbol: '=', name: 'Unchanged' },
} satisfies Record<Change, { symbol: string; name: string }>

export const topologyNames = { before: 'Before changes', after: 'After changes' }

export const replacementOrderLabels = {
  'delete-before-create': 'Delete → Create',
  'create-before-delete': 'Create → Delete',
} satisfies Record<ReplacementOrder, string>

export const countLabel = (count: number, word: string) => `${count} ${word}${count === 1 ? '' : 's'}`

export const serviceIconSrc = (service: Service | null | undefined, icons: ServiceIcons) =>
  service?.icon && Object.hasOwn(icons, service.icon) ? icons[service.icon] : undefined

export const changesByStatus = (nodes: Iterable<Resource | undefined>) => {
  const counts = new Map<Change, number>()
  for (const node of nodes) {
    const change = node?.change ?? 'unchanged'
    counts.set(change, (counts.get(change) || 0) + 1)
  }
  return counts
}

export const shortResourceType = ({ type, provider, service }: Pick<Resource, 'type' | 'provider' | 'service'>) => {
  let name = type.split(/[:/]/).at(-1) || type
  for (const prefix of [provider, service?.replaceAll('-', '_')]) {
    if (prefix && name.startsWith(prefix + '_')) name = name.slice(prefix.length + 1)
  }
  return name.replaceAll('_', ' ')
    .replace(/([a-z0-9])([A-Z])/g, '$1 $2')
    .replace(/([A-Z])([A-Z][a-z])/g, '$1 $2')
    .replace(/\bapi\b/gi, 'API')
    .replace(/\b[a-z]/g, (letter) => letter.toUpperCase())
}

const formatChanges = (counts: ReadonlyMap<Change, number>, compact = false) =>
  [...counts].filter(([change]) => change !== 'unchanged').map(([change, count]) => {
    const label = changeLabels[change]
    return `${compact ? label.split(' ', 1)[0] : label} ${count}`
  }).join(' · ')

export const groupChanges = (members: ReadonlySet<string>, byId: ResourcesById) => {
  const counts = changesByStatus([...members].map((id) => byId.get(id)))
  const change = counts.size === 1 ? counts.keys().next().value : undefined
  const summary = formatChanges(counts) || changeLabels.unchanged
  return { change, summary, compactSummary: counts.size > 1 ? formatChanges(counts, true) : summary }
}

export const changeSummary = (item: HierarchyItem | ProjectedItem, byId: ResourcesById) =>
  item.group
    ? groupChanges(item.members, byId).summary
    : changeLabels[item.node.change ?? 'unchanged']
