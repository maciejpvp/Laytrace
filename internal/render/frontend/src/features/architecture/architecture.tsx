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
import type { Graph, ServiceIcons } from '../../lib/graph.types'
import { symbols } from './icons'
import { ChangeSummary } from '../diagram/change-summary'
import { ChangeBadge } from './change-badge'
import { changeKind, changeText, overview, participants, workflows, type Component, type Diagram, type Selection, type View } from './model'
import { Inspector } from './inspector'
import { Overview } from './overview'
import { Sequence } from './sequence'
import './architecture.css'

const exportTheme = new URLSearchParams(location.search).get('export')
const exporting = exportTheme === 'light' || exportTheme === 'dark'
const selectedView = () => new URLSearchParams(location.hash.slice(1))

export type Presentation = {
  nodes: Map<string, Component>
  card: (id: string) => ReactNode
  inspect: (page: Selection) => void
  selected?: Selection
}

export function Architecture({ doc, graph, icons }: { doc: Diagram; graph: Graph; icons: ServiceIcons }) {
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
  const flows = useMemo(() => workflows(doc), [doc])
  const flow = flows.find(item => item.id === params.get('workflow'))
  const trail: Component[] = []
  let view: View = doc
  if (!flow) {
    for (const id of params.get('component')?.split('/') ?? []) {
      const node = view.nodes.find(n => n.id === id)
      if (!node?.internals) break
      trail.push(node)
      view = node.internals
    }
  }
  const path = trail.map(n => n.id).join('/')
  const drawing = useMemo(() => overview(view, view === doc ? graph : undefined), [doc, view, graph])
  const nodes = new Map(view.nodes.map(node => [node.id, node]))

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
  function select(next: string, selection?: Selection) {
    const workflow = selection && 'messages' in selection ? selection.workflow : undefined
    if (selection) opener.current = document.getElementById('search')
    if (flow?.id === workflow && path === next) {
      setPages(selection ? [selection] : [])
      return
    }
    pending.current = selection ?? null
    location.hash = workflow ? 'workflow=' + workflow : next ? 'component=' + next : ''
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
  const drill = (node: Component) => select(path ? path + '/' + node.id : node.id)
  const context = [doc.title, ...trail.map(n => n.name)].join(' / ')
  const title = flow?.name ?? trail.at(-1)?.name ?? doc.title

  function symbol({ icon }: Component) {
    const [family, key] = icon?.split(':') ?? []
    return family === 'aws' ? <ServiceIcon icon={icons[key]} /> :
      <Icon className="service-icon size-6 shrink-0 text-primary" icon={symbols[key] ?? Box} />
  }

  function card(id: string) {
    const node = nodes.get(id)!
    const change = node.change && changeKind[node.change]
    const active = selected && 'node' in selected && selected.node === node
    const service = node.icon?.startsWith('aws:') ? serviceFor({ provider: 'aws', service: node.icon.slice(4) }) : undefined
    const type = service?.name ?? (flow ? 'Participant' : 'Component')
    const meta = [
      node.internals && countLabel(node.internals.nodes.length, 'component'),
      node.functions?.length && countLabel(node.functions.length, 'function'),
      node.endpoints?.length && countLabel(node.endpoints.length, 'endpoint'),
    ].filter(Boolean).join(' · ')
    const expandable = node.internals && !exporting
    return <div key={id} data-diagram-card className="relative size-full min-w-0">
      <Button unstyled data-component={id} data-change={change} aria-label={[node.name, changeText(node.change)].filter(Boolean).join(' · ')} aria-haspopup="dialog" aria-pressed={!!active}
        className={cn('arch-card', cardStyles.button, cardStyles.node, cardStyles.card, cardStyles.statusBorder,
          change && change !== 'unchanged' && [cardStyles.changedCard, cardStyles.changeColor[change]],
          active && cardStyles.selectedCard)} onClick={() => inspect({ node })}>
        <CardFace accent={{ backgroundColor: service?.color ?? 'var(--color-primary)' }} icon={symbol(node)} type={type} badge={<ChangeBadge change={node.change} />}
          topClass={cn(cardStyles.cardTop, expandable && cardStyles.reserveToggle)}>
          <span title={node.name} className={cn('node-name text-sm leading-tight font-medium wrap-anywhere',
            meta ? 'line-clamp-2' : 'line-clamp-3')}>{node.name}</span>
          {meta && <span className={cardStyles.nodeMeta}>{meta}</span>}
        </CardFace>
      </Button>
      {expandable && <Button variant="outline" aria-label={'Explore inside ' + node.name} title="Explore inside"
        className={cardStyles.toggle} onClick={() => drill(node)}>+</Button>}
    </div>
  }
  const presentation = { nodes, card, inspect, selected }
  return <div className="architecture report-workspace">
    {!exporting && <ReportToolbar context={context} provenance={flow ? 'Workflow' : 'Diagram'}
      theme={theme} toggleTheme={toggleTheme} inert={modal} actions={<ArchitectureSearch doc={doc} select={select} />}>
      <ViewPicker flows={flows} flow={flow} parent={path ? () => select(path.split('/').slice(0, -1).join('/')) : undefined} />
    </ReportToolbar>}
    <div className="report-diagram-row relative flex min-h-0 min-w-0 flex-1">
      <main id="stage" className={cn('flex', !exporting ? diagramStageClass : 'min-w-0 flex-1 bg-background')}
        aria-label={title} data-inspecting={!!selected} inert={modal}>
        {!exporting && !flow && <ChangeSummary key={path} components resources={drawing.graph.nodes} edges={drawing.graph.edges}
          icons={icons} available={nodes} selected={selected && 'node' in selected ? selected.node.id : undefined}
          onHover={() => {}} onResource={id => inspect({ node: nodes.get(id)! })} />}
        <Frame key={flow ? 'flow:' + flow.id : path} zoom={zoom} onMeasure={setInitialZoom} inactive={modal} selected={selected}>
          <header className={exporting ? 'arch-heading' : 'sr-only'}>
            <div>{flow ? 'Workflow · ' + [doc.title, changeText(flow.change)].filter(Boolean).join(' · ') : 'Overview · ' + countLabel(nodes.size, 'component')}</div>
            <h1>{title}</h1>
            {doc.source && <p>{doc.source}</p>}
          </header>
          {flow ? <Sequence flow={flow} {...presentation} /> : <Overview {...drawing} {...presentation} />}
        </Frame>
      </main>
      {!exporting && selected && <Inspector view={view} nodes={nodes} flows={path ? [] : flows.filter(w => w !== flow)}
        symbol={symbol} pages={pages} compact={compact}
        close={close} back={() => setPages(pages.slice(0, -1))} navigate={item => setPages([...pages, item])} drill={drill} />}
    </div>
    {!exporting && <MapControls visible={flow ? participants(flow).length : nodes.size} total={nodes.size} unit="components"
      disabled={false} inert={modal} zoomLabel={zoomLabel} fit={() => setZoom(1)}
      zoom={factor => setZoom(Math.min(maxZoom, Math.max(.5, zoom / factor)))}>
      <span className="max-w-[50vw] truncate max-md:max-w-[35vw]" title={doc.source}>
        {compact ? title : doc.source}
      </span>
    </MapControls>}
  </div>
}

// Measure the unscaled sheet, including headings and branch boundaries, once it is complete.
function Frame({ children, zoom, inactive, selected, onMeasure }: {
  children: ReactNode; zoom: number; inactive: boolean; selected?: Selection; onMeasure: (initial: number) => void
}) {
  const viewport = useRef<HTMLDivElement>(null)
  const sheet = useRef<HTMLDivElement>(null)
  useLayoutEffect(() => {
    const area = viewport.current!, page = sheet.current!
    const reveal = () => page.querySelector('[aria-pressed=true]')?.scrollIntoView({ block: 'nearest', inline: 'nearest' })
    if (selected) reveal()
    let revision = 0
    const resize = new ResizeObserver(async () => {
      const current = ++revision
      const w = page.offsetWidth, h = page.offsetHeight
      const fit = Math.min(exporting ? Infinity : 1.5, area.clientWidth / w, area.clientHeight / h)
      if (!fit) return
      if (!page.querySelector('[data-layout]')) return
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
        // PNGs have no tooltip or inspector to distinguish names with the same prefix.
        if (exporting && !page.dataset.ready) {
          const clipped = [...page.querySelectorAll('.node-name')].filter(el => el.scrollHeight > el.clientHeight + 1)
          for (const label of clipped) label.classList.add('arch-long-name')
        }
        await Promise.all([...page.querySelectorAll('img')].map(img => img.decode()))
        requestAnimationFrame(() => {
          if (current !== revision) return
          page.dataset.ready = 'true'
          if (exporting) {
            Object.assign(window, { laytraceExport: [w, h] })
            document.documentElement.dataset.viewport = innerWidth + 'x' + innerHeight
          }
        })
      } catch {
        if (exporting) Object.assign(window, { laytraceExport: [] })
      }
    })
    resize.observe(area)
    resize.observe(page)
    return () => { revision++; resize.disconnect() }
  }, [zoom, selected, onMeasure])
  return <div className="arch-viewport" ref={viewport}>
    <div><article ref={sheet} inert={exporting || inactive}>{children}</article></div>
  </div>
}
