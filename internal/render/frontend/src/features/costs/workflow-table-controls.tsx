import type { ReactNode } from 'react'
import { useRef } from 'react'
import { cn } from '../../lib/utils'
import { Button } from '../../ui/button'
import { Input } from '../../ui/input'
import { NativeSelect } from '../../ui/native-select'
import { workflowBasisLabels } from './workflow-table'
import type { CostOrder, PricingFilter, WorkflowBasis } from './workflow-table'

export function WorkflowBasisSelect({ label, value, onChange }: {
  label: string; value: WorkflowBasis; onChange: (basis: WorkflowBasis) => void
}) {
  return (
    <NativeSelect size="sm" aria-label={label} value={value}
      onChange={(event) => onChange(event.currentTarget.value as WorkflowBasis)}>
      {Object.entries(workflowBasisLabels).map(([basis, name]) => <option key={basis} value={basis}>{name}</option>)}
    </NativeSelect>
  )
}

export type WorkflowTableFilter = { query: string; pricing: PricingFilter; order: CostOrder }
export const defaultWorkflowTableFilter: WorkflowTableFilter = { query: '', pricing: 'all', order: 'report' }

export function WorkflowTableControls({ filter, onChange, list = false, children }: {
  filter: WorkflowTableFilter; onChange: (filter: WorkflowTableFilter) => void; list?: boolean; children?: ReactNode
}) {
  const searchLabel = list ? 'Search workflows' : 'Search operations'
  const search = useRef<HTMLInputElement>(null)
  const filtered = Boolean(filter.query || filter.pricing !== 'all' || filter.order !== 'report')
  return (
    <div className={cn('flex flex-wrap items-center gap-1.5', list &&
      'max-sm:grid max-sm:w-full max-sm:grid-cols-2 max-sm:[&>[data-slot=native-select-wrapper]]:w-full')}>
      <Input ref={search} type="search" aria-label={searchLabel} placeholder={searchLabel}
        className="h-8 w-48 max-w-full text-xs max-sm:w-full" value={filter.query}
        onChange={(event) => onChange({ ...filter, query: event.currentTarget.value })} />
      <NativeSelect size="sm" aria-label={list ? 'Workflow pricing status' : 'Operation pricing status'} value={filter.pricing}
        onChange={(event) => onChange({ ...filter, pricing: event.currentTarget.value as PricingFilter })}>
        <option value="all">All pricing statuses</option>
        <option value="full">Fully priced</option>
        <option value="partial">Partially priced</option>
        <option value="unpriced">Unpriced</option>
        {list && <option value="absent">Absent in this snapshot</option>}
      </NativeSelect>
      {filtered && <Button type="button" size="sm" variant="ghost" className="h-8 px-2 text-xs" onClick={() => {
        onChange(defaultWorkflowTableFilter)
        search.current?.focus()
      }}>Reset filters</Button>}
      {children}
      <NativeSelect size="sm" aria-label={list ? 'Sort workflows' : 'Sort operations'} value={filter.order}
        onChange={(event) => onChange({ ...filter, order: event.currentTarget.value as CostOrder })}>
        <option value="report">Report order</option>
        <option value="ascending">Cost ↑</option>
        <option value="descending">Cost ↓</option>
      </NativeSelect>
    </div>
  )
}
