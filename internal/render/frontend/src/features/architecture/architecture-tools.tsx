import { ArrowLeft, Box, Cable, Check, ChevronDown, Code, Network } from 'lucide-react'
import { useEffect, useMemo, useRef, useState } from 'react'
import { SegmentButton } from '../../components/segment-button'
import { menuItemClass, menuPanelClass, segmentedControlClass } from '../../components/overlay-styles'
import { Button } from '../../ui/button'
import { Icon } from '../../ui/icon'
import { DropdownMenu } from 'radix-ui'
import { DiagramSearch } from '../diagram/resource-search'
import { ChangeBadge } from './change-badge'
import { search, type Diagram, type Selection, type Workflow } from './model'

export function ViewPicker({ flows, flow, parent }: { flows: Workflow[]; flow?: Workflow; parent?: () => void }) {
  return <div role="group" aria-label="Diagram views" className={segmentedControlClass}>
    {parent && <Button variant="ghost" size="icon-xs" aria-label="Parent diagram" title="Parent diagram"
      onClick={parent}><Icon icon={ArrowLeft} /></Button>}
    <SegmentButton group="diagram-mode" pressed={!flow && !parent} size="sm" onClick={() => { location.hash = '' }}>
      Overview
    </SegmentButton>
    {!!flows.length && <DropdownMenu.Root modal={false}>
      <DropdownMenu.Trigger asChild>
        <SegmentButton group="diagram-mode" pressed={!!flow} size="sm" title={flow?.name ?? 'Workflows'}
          aria-label={flow ? 'Workflows · ' + flow.name : 'Workflows'} className="max-w-[min(31vw,18rem)] gap-1">
          <span className="truncate">{flow?.name ?? 'Workflows'}</span>
          {flow?.change && <span className="max-md:hidden"><ChangeBadge change={flow.change} /></span>}
          <Icon icon={ChevronDown} className="size-3.5 text-muted-foreground" />
        </SegmentButton>
      </DropdownMenu.Trigger>
      <DropdownMenu.Portal>
        <DropdownMenu.Content aria-label="Workflows" className={menuPanelClass} sideOffset={4} collisionPadding={12} loop
          style={{ maxHeight: 'min(22rem, var(--radix-dropdown-menu-content-available-height))' }}>
          <DropdownMenu.RadioGroup value={flow?.id ?? ''} onValueChange={id => { location.hash = 'workflow=' + id }}>
            {flows.map(w => <DropdownMenu.RadioItem key={w.id} value={w.id} className={menuItemClass}>
              <span className="min-w-0 flex-1 wrap-anywhere">{w.name}</span>
              <ChangeBadge change={w.change} />
              <DropdownMenu.ItemIndicator><Icon icon={Check} className="size-3.5 text-primary" /></DropdownMenu.ItemIndicator>
            </DropdownMenu.RadioItem>)}
          </DropdownMenu.RadioGroup>
        </DropdownMenu.Content>
      </DropdownMenu.Portal>
    </DropdownMenu.Root>}
  </div>
}

const pageSize = 50

export function ArchitectureSearch({ doc, select }: { doc: Diagram; select: (path: string, selection: Selection) => void }) {
  const input = useRef<HTMLInputElement>(null)
  const root = useRef<HTMLDivElement>(null)
  const [query, setQuery] = useState('')
  const [open, setOpen] = useState(false)
  const [page, setPage] = useState(0)
  const matches = useMemo(() => query.trim() ? search(doc, query) : [], [doc, query])
  const offset = page * pageSize

  useEffect(() => {
    function key(event: KeyboardEvent) {
      if (event.key === '/' && !(event.target instanceof HTMLInputElement) && !root.current?.closest('[inert]')) {
        event.preventDefault()
        setOpen(true)
        requestAnimationFrame(() => { input.current?.focus(); input.current?.select() })
      }
      if (event.key === 'Escape' && open) {
        event.stopPropagation()
        setOpen(false)
        const toggle = root.current?.querySelector<HTMLButtonElement>('#search-toggle')
        if (toggle?.offsetWidth) toggle.focus()
        else input.current?.focus()
      }
    }
    function dismiss(event: PointerEvent) {
      if (!root.current?.contains(event.target as Node)) setOpen(false)
    }
    document.addEventListener('keydown', key)
    document.addEventListener('pointerdown', dismiss)
    return () => {
      document.removeEventListener('keydown', key)
      document.removeEventListener('pointerdown', dismiss)
    }
  }, [open])

  return <DiagramSearch label="Search diagram" maxLength={128} search={input} searchRoot={root} query={query}
    compactOpen={open} toggleSearch={() => setOpen(!open)} searching={open && !!query.trim()}
    showResults={() => setOpen(true)} changeQuery={text => { setQuery(text); setPage(0); setOpen(true) }}
    page={page} offset={offset} total={matches.length} changePage={setPage}
    results={matches.slice(offset, offset + pageSize).map(({ name, context, path, selection }, i) => ({
      name, context, id: String(offset + i), title: name + ' · ' + context,
      icon: <Icon className="size-4 text-muted-foreground" icon={'messages' in selection ? Cable
        : selection.method ? Code : selection.endpoint ? Network : Box} />,
      onClick: () => { setOpen(false); select(path, selection) },
    }))} />
}
