import { useEffect, useLayoutEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { Box } from 'lucide-react'
import { countLabel } from '../../lib/graph-view'
import { serviceFor } from '../../lib/graph-projection'
import { cn } from '../../lib/utils'
import { Button } from '../../ui/button'
import { Icon } from '../../ui/icon'
import { ReportToolbar } from '../diagram/toolbar'
import { cameraConfig } from '../diagram/use-camera'
import { MapControls } from '../diagram/map-controls'
import { CardFace, cardStyles } from '../diagram/resource-card'
import { diagramStageClass } from '../diagram/diagram'
import { ArchitectureSearch, ViewPicker } from './architecture-tools'
import { ServiceIcon } from '../../components/service-icon'
import { useTheme } from '../../hooks/use-theme'
import type { ServiceIcons } from '../../lib/graph.types'
import { symbols } from './icons'
import { ChangeSummary } from '../diagram/change-summary'
import { ChangeBadge } from './change-badge'
import { changeKind, changeText, comparisonNotice, componentResource, prepareView, participants, workflows, type Component, type Diagram, type SearchSelection, type Selection, qualification } from './model'
import { Inspector } from './inspector'
import { Overview } from './overview'
import { hashFor, locate, project } from './projection'
import { workflowScene } from './workflow'
import './architecture.css'

const exportTheme = new URLSearchParams(location.search).get('export')
const exporting = exportTheme === 'light' || exportTheme === 'dark'
const aspect = exporting ? Number(new URLSearchParams(location.search).get('aspect')) || innerWidth / innerHeight : undefined
const selectedView = () => new URLSearchParams(location.hash.slice(1))

export type Presentation = {
  nodes: Map<string, Component>
  compact: boolean
  exporting: boolean
  aspect?: number
  card: (id: string, occurrence: string) => ReactNode
  inspect: (page: Selection) => void
  selected?: Selection
}

export function Architecture({ doc: input, icons }: { doc: Diagram; icons: ServiceIcons }) {
  const doc = useMemo(() => prepareView(input), [input])
  const { theme, toggleTheme } = useTheme()
  const [params, setParams] = useState(selectedView)
  const [manualZoom, setZoom] = useState<number>()
  const [initialZoom, setInitialZoom] = useState(1)
  const zoom = manualZoom ?? initialZoom
  const maxZoom = Math.max(64, initialZoom * 2, zoom)
  const zoomLabel = useRef<HTMLOutputElement>(null)
  useLayoutEffect(() => {
    if (zoomLabel.current) zoomLabel.current.textContent = Math.round(zoom * 100) + '%'
  }, [zoom])
  const [compact, setCompact] = useState(() => matchMedia('(max-width: 639px)').matches)
  const [pages, setPages] = useState<Selection[]>([])
  const opener = useRef<HTMLElement | null>(null)
  const pending = useRef<Selection | null>(null)
  const parents = useRef(new Map<string, string>())
  const flows = useMemo(() => workflows(doc), [doc])
  const current = useMemo(() => locate(doc, flows, params), [doc, flows, params])
  const { selector, trail, scope, focus, flow, catalog, view } = current
  const views = doc.schemaVersion === 2 ? doc.views : undefined
  const defaultView = doc.schemaVersion === 2 ? doc.defaultView : 'overview'
  const path = trail.map(n => n.id).join('/')
  const resources = useMemo(() => view.nodes.map(componentResource), [view])
  const nodes = useMemo(() => new Map(catalog.nodes.map(node => [node.id, node])), [catalog])
  const [groups, setGroups] = useState(new Map<string, Set<string>>())
  const collapsed = useMemo(() => groups.get(selector) ?? new Set(
    focus ? [] : scope?.groups?.filter(g => g.collapsed).map(g => g.id)
  ), [groups, selector, scope, focus])
  const scene = useMemo(() => flow ? workflowScene(flow, nodes) : project(view, scope, collapsed, focus, exporting),
    [flow, nodes, view, scope, collapsed, focus])
  const restore = useRef<string | null>(null)
  function toggle(group: string) {
    setPages([])
    restore.current = group
    const next = new Set(collapsed)
    if (!next.delete(group)) next.add(group)
    setGroups(new Map(groups).set(selector, next))
  }

  function inspect(page: Selection) {
    if (document.activeElement instanceof HTMLElement && !document.activeElement.closest('#arch-inspector')) {
      opener.current = document.activeElement.closest('#change-summary')?.querySelector('button') ?? document.activeElement
    }
    setPages([page])
  }
  function close() {
    setPages([])
    const element = opener.current
    opener.current = null
    requestAnimationFrame(() => {
      const toggle = element?.id === 'search' && document.getElementById('search-toggle')
      const target = toggle && toggle.offsetWidth ? toggle : element
      target?.focus({ preventScroll: true })
    })
  }
  function select(next: string, selection?: SearchSelection) {
    const workflow = selection && 'messages' in selection ? selection.workflow : undefined
    let target = workflow ? 'workflow:' + workflow : next ? 'component:' + next : 'overview'
    if (selection) {
      opener.current = document.getElementById('search')
      if (views && !workflow && !next) {
        const operation = 'messages' in selection ? doc.connections.find(c => c === selection.messages[0])?.id : undefined
        const here = 'node' in selection ? view.nodes.includes(selection.node) : view.connections.includes(selection.messages[0])
        const match = !here && views.find(v => 'node' in selection ? v.nodes.includes(selection.node.id)
          : operation && v.connections.includes(operation))
        const related = !here && !match && 'node' in selection && flows.find(f => participants(f).includes(selection.node.id))
        target = here ? selector : match ? 'view:' + match.id : related ? 'workflow:' + related.id : defaultView
        if (!here || collapsed.size) setGroups(new Map(groups).set(target, new Set()))
      }
    }
    if (selector === target && !current.invalid) {
      setPages(selection ? [selection] : [])
      return
    }
    pending.current = selection ?? null
    location.hash = hashFor(target)
  }

  useEffect(() => {
    const change = () => {
      setParams(selectedView())
      setZoom(undefined)
      setPages(pending.current ? [pending.current] : [])
      pending.current = null
    }
    window.addEventListener('hashchange', change)
    return () => window.removeEventListener('hashchange', change)
  }, [])
  useEffect(() => {
    if (exporting) return
    const viewport = matchMedia('(max-width: 639px)')
    const resize = () => setCompact(viewport.matches)
    viewport.addEventListener('change', resize)
    return () => viewport.removeEventListener('change', resize)
  }, [])
  useLayoutEffect(() => {
    if (exporting) document.documentElement.classList.toggle('dark', exportTheme === 'dark')
  }, [theme])

  const selected = pages.at(-1)
  const modal = compact && !!selected
  function drill(node: Component) {
    if (views && !path && view.nodes.includes(node)) parents.current.set(node.id, selector)
    select(path ? path + '/' + node.id : node.id)
  }
  const context = [doc.title, ...trail.map(n => n.name)].join(' / ')
  const title = flow?.name ?? focus?.name ?? scope?.name ?? trail.at(-1)?.name ?? doc.title
  const parent = focus ? () => { location.hash = hashFor('view:' + scope!.id) } :
    path ? () => {
      if (trail.length === 1 && views) {
        const owner = views.find(v => v.nodes.includes(trail[0].id))
        location.hash = hashFor(parents.current.get(trail[0].id) ?? (owner ? 'view:' + owner.id : defaultView))
      } else select(path.split('/').slice(0, -1).join('/'))
    } : undefined
  const provenance = comparisonNotice(doc, flows, scope)
  const evidence = path ? trail.flatMap(n => n.evidence ?? []) : (flow ?? scope)?.evidence
  const changedFlows = scope?.kind === 'review' && flows
    .filter(w => w.change && changeKind[w.change] !== 'unchanged')
    .map(w => w.name + ' ' + changeText(w.change)).join(', ')
  const notice = [flow?.change === 'deleted' && 'Historical workflow', trail.some(n => n.change === 'deleted') && 'Historical component',
    changedFlows, current.invalid && 'Unknown link · showing default view', provenance, scope?.environment,
    flow?.applicability, qualification({ evidence })].filter(Boolean).join(' · ')
  const heading = flow ? ['Workflow', doc.title, changeText(flow.change)] :
    focus ? ['Group', scope?.name] : [path ? 'Component' : scope?.kind ?? 'Overview', countLabel(view.nodes.length, 'component')]

  function symbol({ icon }: Component) {
    const [family, key] = icon?.split(':') ?? []
    return family === 'aws' ? <ServiceIcon icon={icons[key]} /> :
      <Icon className="service-icon size-6 shrink-0 text-primary" icon={symbols[key] ?? Box} />
  }

  function card(id: string, occurrence: string) {
    const node = nodes.get(id)!
    const change = node.change && changeKind[node.change]
    const active = selected && 'node' in selected && selected.node === node && (!selected.occurrence || selected.occurrence === occurrence)
    const service = node.icon?.startsWith('aws:') ? serviceFor(componentResource(node)) : undefined
    const external = focus && !scene.nodes.find(n => n.id === occurrence)?.parent
    const type = [qualification(node), external && 'External', node.role ?? service?.name ?? node.technology].filter(Boolean).join(' · ')
    const meta = node.responsibility || [
      node.internals && countLabel(node.internals.nodes.length, 'component'),
      node.functions?.length && countLabel(node.functions.length, 'function'),
      node.endpoints?.length && countLabel(node.endpoints.length, 'endpoint'),
    ].filter(Boolean).join(' · ')
    const expandable = node.internals && !exporting
    return <div key={id} data-diagram-card className="relative size-full min-w-0">
      <Button unstyled data-component={id} data-change={change} aria-label={[node.name, changeText(node.change)].filter(Boolean).join(' · ')} aria-haspopup="dialog" aria-pressed={!!active}
        className={cn('arch-card', cardStyles.button, cardStyles.node, cardStyles.card, cardStyles.statusBorder,
          change && change !== 'unchanged' && [cardStyles.changedCard, cardStyles.changeColor[change]],
          active && cardStyles.selectedCard)} onClick={() => inspect({ node, occurrence })}>
        <CardFace accent={{ backgroundColor: service?.color ?? 'var(--color-primary)' }} icon={symbol(node)} type={type} badge={<ChangeBadge change={node.change} />}
          topClass={cn(cardStyles.cardTop, expandable && cardStyles.reserveToggle)}>
          <span title={node.name} className="node-name text-sm leading-tight font-medium wrap-anywhere">{node.name}</span>
          {meta && <span className="node-meta text-xs wrap-anywhere text-muted-foreground">{meta}</span>}
        </CardFace>
      </Button>
      {expandable && <Button variant="outline" aria-label={'Explore inside ' + node.name} title="Explore inside"
        className={cardStyles.toggle} onClick={() => drill(node)}>+</Button>}
    </div>
  }
  const compactExport = exporting && (!!focus || scene.nodes.length >= 8)
  const presentation = { compact: compactExport, nodes, card, inspect, selected, exporting, aspect }
  return <div className="architecture report-workspace" data-compact={compactExport || undefined}>
    {!exporting && <ReportToolbar context={context} provenance={flow ? 'Workflow' : 'Diagram'}
      theme={theme} toggleTheme={toggleTheme} inert={modal} actions={<ArchitectureSearch doc={doc} flows={flows} select={select} />}>
      <ViewPicker flows={flows} current={current} views={views} parent={parent}
        expand={() => setGroups(new Map(groups).set(selector, new Set()))} />
    </ReportToolbar>}
    {!exporting && (notice || !!evidence?.length) && <div role="status" inert={modal} className="max-h-[20vh] overflow-auto bg-card px-3 py-1 text-center text-xs">
      {notice}
      {!!evidence?.length && <Button unstyled className="mx-1 cursor-pointer underline" aria-haspopup="dialog"
        onClick={() => inspect({ control: title, evidence, occurrence: ':' + selector })}>Evidence</Button>}
    </div>}
    <div className="report-diagram-row relative flex min-h-0 min-w-0 flex-1">
      <main id="stage" className={cn('flex', !exporting ? diagramStageClass : 'min-w-0 flex-1 bg-background')}
        aria-label={title} data-inspecting={!!selected} inert={modal}>
        {!exporting && !flow && <ChangeSummary key={selector} components resources={resources} edges={[]}
          icons={icons} available={nodes} selected={selected && 'node' in selected ? selected.node.id : undefined}
          onHover={() => {}} onResource={id => {
            if (collapsed.size) setGroups(new Map(groups).set(selector, new Set()))
            inspect({ node: nodes.get(id)! })
          }} />}
        <Frame key={selector + '/' + [...collapsed].join('/')} restore={restore} zoom={zoom} onMeasure={setInitialZoom} inactive={modal} selected={selected}>
          <header className={exporting ? 'arch-heading' : 'sr-only'}>
            <div>{heading.filter(Boolean).join(' · ')}</div>
            <h1>{title}</h1>
            {notice && <p>{notice}</p>}
            {doc.source && <p>{doc.source}</p>}
          </header>
          <Overview {...presentation} scene={scene} toggle={toggle} />
        </Frame>
      </main>
      {!exporting && selected && <Inspector view={'node' in selected && !view.nodes.includes(selected.node) ? catalog : view} nodes={nodes} flows={path ? [] : flows.filter(w => w !== flow)}
        symbol={symbol} pages={pages} compact={compact}
        close={close} back={() => setPages(pages.slice(0, -1))} navigate={item => setPages([...pages, item])} drill={drill} />}
    </div>
    {!exporting && <MapControls visible={flow ? participants(flow).length : view.nodes.length} total={nodes.size} unit="components"
      disabled={false} inert={modal} zoomLabel={zoomLabel} fit={() => setZoom(1)}
      zoom={factor => setZoom(Math.min(maxZoom, Math.max(.5, zoom / factor)))}>
      <span className="max-w-[50vw] truncate max-md:max-w-[35vw]" title={doc.source}>
        {compact ? title : doc.source}
      </span>
    </MapControls>}
  </div>
}

// Measure the unscaled sheet, including headings and branch boundaries, once it is complete.
function Frame({ children, zoom, inactive, selected, onMeasure, restore }: {
  restore: React.RefObject<string | null>
  children: ReactNode; zoom: number; inactive: boolean; selected?: Selection; onMeasure: (initial: number) => void
}) {
  const viewport = useRef<HTMLDivElement>(null)
  const sheet = useRef<HTMLDivElement>(null)
  useLayoutEffect(() => {
    const area = viewport.current!, page = sheet.current!
    const reveal = () => page.querySelector('[aria-pressed=true]')?.scrollIntoView({ block: 'nearest', inline: 'center' })
    if (selected) reveal()
    function invalidate() {
      if (!exporting) return
      delete page.dataset.ready
      delete document.documentElement.dataset.viewport
      Object.assign(window, { laytraceExport: undefined })
    }
    invalidate()
    let revision = 0
    const resize = new ResizeObserver(async () => {
      invalidate()
      const current = ++revision
      const w = page.offsetWidth, h = page.offsetHeight
      const fit = Math.min(exporting ? Infinity : 1.5, area.clientWidth / w, area.clientHeight / h)
      if (!fit) return
      if (!page.querySelector('[data-layout]')) {
        if (exporting && page.querySelector('[role=alert]')) Object.assign(window, { laytraceExport: [] })
        return
      }
      if (!exporting) {
        onMeasure(innerWidth <= cameraConfig.mobileMaxWidth
          ? Math.max(1, area.clientWidth / cameraConfig.mobileInitialWidth / fit) : 1)
      }
      const scale = fit * zoom
      page.style.transform = 'scale(' + scale + ')'
      page.parentElement!.style.width = w * scale + 'px'
      page.parentElement!.style.height = h * scale + 'px'
      if (selected) reveal()
      if (!exporting && page.dataset.ready) return
      try {
        await document.fonts.ready
        await Promise.all([...page.querySelectorAll('img')].map(img => img.decode()))
        requestAnimationFrame(() => {
          if (current !== revision || page.offsetWidth !== w || page.offsetHeight !== h) return
          if (exporting) {
            const bounds = page.getBoundingClientRect()
            const clipped = [...page.querySelectorAll('.arch-card, .arch-caption, .arch-group-title, .arch-shape')].some(el => {
              const rect = el.getBoundingClientRect()
              return rect.left < bounds.left - 1 || rect.top < bounds.top - 1 ||
                rect.right > bounds.right + 1 || rect.bottom > bounds.bottom + 1 ||
                el.scrollHeight > el.clientHeight + 1 || el.scrollWidth > el.clientWidth + 1
            })
            if (clipped) {
              Object.assign(window, { laytraceExport: [] })
              return
            }
          }
          page.dataset.ready = 'true'
          if (restore.current) {
            page.querySelector<HTMLElement>('[data-group-toggle="' + restore.current + '"]')?.focus()
            restore.current = null
          }
          if (exporting) {
            Object.assign(window, { laytraceExport: [w, h] })
            document.documentElement.dataset.viewport = innerWidth + 'x' + innerHeight
          }
        })
      } catch {
        if (exporting && current === revision) Object.assign(window, { laytraceExport: [] })
      }
    })
    resize.observe(area)
    resize.observe(page)
    return () => { revision++; invalidate(); resize.disconnect() }
  }, [zoom, selected, onMeasure])
  return <div className="arch-viewport" ref={viewport}>
    <div><article ref={sheet} inert={exporting || inactive}>{children}</article></div>
  </div>
}
