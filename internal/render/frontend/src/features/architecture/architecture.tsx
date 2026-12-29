import { useEffect, useLayoutEffect, useRef, useState, type ReactNode } from 'react'
import { Box, Maximize, Minus, Moon, Plus, Sun, X } from 'lucide-react'
import { ServiceIcon } from '../../components/service-icon'
import { useTheme } from '../../hooks/use-theme'
import type { Graph, ServiceIcons } from '../../lib/graph.types'
import { symbols } from './icons'
import type { Component, Diagram } from './model'
import { Overview } from './overview'
import { Sequence } from './sequence'
import './architecture.css'

const exportTheme = new URLSearchParams(location.search).get('export')
const exporting = exportTheme === 'light' || exportTheme === 'dark'
const selectedView = () => new URLSearchParams(location.hash.slice(1)).get('workflow') ?? ''

export type Presentation = {
  nodes: Map<string, Component>
  card: (id: string) => ReactNode
  inspect: (title: string, text?: string) => void
}

export function Architecture({ doc, graph, icons }: { doc: Diagram; graph: Graph; icons: ServiceIcons }) {
  const { theme, toggleTheme } = useTheme()
  const [id, setId] = useState(selectedView)
  const [zoom, setZoom] = useState(1)
  const [detail, setDetail] = useState<{ title: string; text?: string }>()
  const dialog = useRef<HTMLDialogElement>(null)
  const flow = doc.workflows?.find(item => item.id === id)
  const nodes = new Map(doc.nodes.map(node => [node.id, node]))

  useEffect(() => {
    const change = () => {
      setId(selectedView())
      setZoom(1)
      dialog.current?.close()
    }
    window.addEventListener('hashchange', change)
    return () => window.removeEventListener('hashchange', change)
  }, [])
  useLayoutEffect(() => {
    if (exporting) document.documentElement.classList.toggle('dark', exportTheme === 'dark')
  }, [theme])

  function inspect(title: string, text?: string) {
    setDetail({ title, text })
    dialog.current?.showModal()
  }
  function card(id: string) {
    const { name, icon, description } = nodes.get(id)!
    const [family, key] = icon?.split(':') ?? []
    const Symbol = symbols[key] ?? Box
    return <button key={id} className="arch-card" data-component={id} onClick={() => inspect(name, description)}>
      {family === 'aws' ? <ServiceIcon icon={icons[key]} /> : <Symbol size={25} aria-hidden />}
      <span className={Array.from(name).length > 30 ? 'text-[13px]' : undefined}>{name}</span>
    </button>
  }
  const presentation = { nodes, card, inspect }
  const heading = flow
    ? flow.name === doc.title ? 'Workflow' : 'Workflow · ' + doc.title
    : 'Overview · ' + nodes.size + (nodes.size === 1 ? ' component' : ' components')
  return <main className="architecture">
    {!exporting && <nav aria-label="Diagram controls">
      <select aria-label="View" value={flow?.id ?? ''} onChange={event => {
        location.hash = event.target.value ? 'workflow=' + event.target.value : ''
      }}>
        <option value="">Overview</option>
        {doc.workflows?.map(w => <option key={w.id} value={w.id}>{w.name}</option>)}
      </select>
      <button aria-label="Zoom out" onClick={() => setZoom(Math.max(.5, zoom / 1.25))}><Minus /></button>
      <button aria-label="Fit diagram" onClick={() => setZoom(1)}><Maximize /></button>
      <button aria-label="Zoom in" onClick={() => setZoom(Math.min(64, zoom * 1.25))}><Plus /></button>
      <button aria-label="Toggle theme" onClick={toggleTheme}>{theme === 'dark' ? <Sun /> : <Moon />}</button>
    </nav>}
    <Frame key={flow?.id ?? ''} zoom={zoom}>
      <header>
        <div>{heading}</div>
        <h1>{flow?.name ?? doc.title}</h1>
        {doc.source && <p>{doc.source}</p>}
      </header>
      {flow ? <Sequence flow={flow} {...presentation} /> : <Overview graph={graph} {...presentation} />}
    </Frame>
    {!exporting && <dialog ref={dialog} aria-labelledby="detail-title">
      <button aria-label="Close" onClick={() => dialog.current?.close()}><X /></button>
      <h2 id="detail-title">{detail?.title}</h2>
      <p>{detail?.text}</p>
    </dialog>}
  </main>
}

// Measure the unscaled sheet, including headings and branch boundaries, once it is complete.
function Frame({ children, zoom }: { children: ReactNode; zoom: number }) {
  const viewport = useRef<HTMLDivElement>(null)
  const sheet = useRef<HTMLDivElement>(null)
  useLayoutEffect(() => {
    const area = viewport.current!, page = sheet.current!
    let revision = 0
    const resize = new ResizeObserver(async () => {
      const current = ++revision
      const w = page.offsetWidth, h = page.offsetHeight
      const scale = Math.min(exporting ? Infinity : 1.5, area.clientWidth / w, area.clientHeight / h) * zoom
      page.style.transform = 'scale(' + scale + ')'
      page.parentElement!.style.width = w * scale + 'px'
      page.parentElement!.style.height = h * scale + 'px'
      if (!page.querySelector('[data-layout]')) return
      try {
        await document.fonts.ready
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
  }, [zoom])
  return <div className="arch-viewport" ref={viewport}>
    <div><article ref={sheet} inert={exporting}>{children}</article></div>
  </div>
}
