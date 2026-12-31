import { Boxes, ChevronRight } from 'lucide-react'
import { useLayoutEffect, useRef, type ReactNode } from 'react'
import { DetailSection, DetailSections, Metadata, type MetadataRow } from '../../components/detail-sections'
import { Dock } from '../../components/dock'
import { ResizeHandle } from '../../components/resize-handle'
import { Dialog as RadixDialog } from 'radix-ui'
import { Dialog } from '../../ui/dialog'
import { InspectorHeader, inspectorStyles } from '../inspector/details-dialog'
import { List } from '../../ui/list'
import { DetailRow, EndpointRow } from '../inspector/details'
import { Button } from '../../ui/button'
import { ChangeBadge } from './change-badge'
import {
  changeText, interaction, participants, routeName, type Component, type Details,
  type EvidenceSet, type Method, type Notes, type Selection, type Shape, type View, type Workflow,
} from './model'

type Navigate = (selection: Selection) => void

function Link({ children, onClick }: { children: ReactNode; onClick: () => void }) {
  return <DetailRow onClick={onClick}>
    <span className="flex items-center justify-between gap-1">
      <span className="min-w-0 font-medium whitespace-normal wrap-anywhere">{children}</span>
      <ChevronRight className="size-3.5 text-muted-foreground" />
    </span>
  </DetailRow>
}

function Fields({ title, data }: { title: string; data?: Shape }) {
  if (!data || (typeof data !== 'string' && !Object.keys(data).length)) return null
  return <DetailSection title={title} value={title}>
    {typeof data === 'string' ? <code>{data}</code> :
      <dl className="arch-fields">{Object.entries(data).map(([field, value]) =>
        <div key={field}><dt>{field}</dt><dd>{value}</dd></div>)}</dl>}
  </DetailSection>
}

function Evidence({ evidence }: EvidenceSet) {
  return evidence?.map((e, i) => <p key={i}>
    {[e.basis, e.file + (e.line ? ':' + e.line : ''), e.symbol, e.applicability, e.reason].filter(Boolean).join(' · ')}
  </p>)
}

function References({ notes }: { notes: Notes }) {
  return <>
    <Fields title="Errors" data={notes.errors} />
    {notes.source && <DetailSection title="Source" value="Source"><code>{notes.source}</code></DetailSection>}
    {notes.code && <DetailSection title="Code" value="Code"><pre>{notes.code}</pre></DetailSection>}
    {notes.sections?.map((s, i) =>
      <DetailSection key={i} title={s.title} value={'custom' + i}><p>{s.text}</p></DetailSection>)}
  </>
}

const openContract = ['Input', 'Output', 'Request', 'Response', 'Errors', 'Source']

function Implementation({ method }: { method: Method }) {
  return <DetailSections type="multiple" defaultValue={openContract}>
    {method.description && <p>{method.description}</p>}
    <Fields title="Input" data={method.input} />
    <Fields title="Output" data={method.output} />
    <References notes={method} />
  </DetailSections>
}

function Operation({ target, details, navigate }: { target: Component; details: Details; navigate: Navigate }) {
  const d = interaction(target, details)
  const rows: MetadataRow[] = []
  if (d.protocol) rows.push(['Protocol', d.protocol])
  if (d.mode) rows.push(['Communication', d.mode === 'async' ? 'Asynchronous' : 'Synchronous'])
  if (d.authentication) rows.push(['Authentication', d.authentication])
  return <DetailSections type="multiple" defaultValue={openContract}>
    {d.description && <p>{d.description}</p>}
    {rows.length > 0 && <Metadata rows={rows} />}
    {d.handler && <Link onClick={() => navigate({ node: target, method: d.handler })}>Handler · {d.handler.name}</Link>}
    <Fields title="Request" data={d.request} />
    <Fields title="Response" data={d.response} />
    <References notes={d} />
  </DetailSections>
}

function ComponentDetails({ node, view, flows, navigate, drill }: {
  node: Component; view: View; flows: Workflow[]; navigate: Navigate; drill: () => void
}) {
  const related = flows.filter(flow => participants(flow).includes(node.id))
  const links = view.connections.filter(m => m.from === node.id || m.to === node.id)
  const incoming = links.filter(m => m.to === node.id && m.details?.endpoint)
  const count = incoming.length + (node.endpoints?.length ?? 0)
  return <>
    <p>{[node.id, node.role, node.technology, ...node.identifiers ?? []].filter(Boolean).join(' · ')}</p>
    {node.responsibility && <p>{node.responsibility}</p>}
    <Evidence {...node} />
    {node.internals && <Button className="my-2 w-full text-xs" variant="outline" size="sm" onClick={drill}><Boxes />Explore inside</Button>}
    <DetailSections type="multiple" defaultValue={['overview', 'methods', 'endpoints', 'related']}>
      {node.description && <DetailSection title="Overview" value="overview"><p>{node.description}</p></DetailSection>}
      {!!node.responsibilities?.length && <DetailSection title="Responsibilities" value="roles">
        <ul className="list-disc space-y-1 px-5 py-1 text-xs">{node.responsibilities.map((r, i) => <li key={i}>{r}</li>)}</ul>
      </DetailSection>}
      {count > 0 && <DetailSection title={`Endpoints (${count})`} value="endpoints">
        {incoming.map((m, i) => <Link key={i} onClick={() => navigate({ messages: [m] })}>{routeName(m.details!)}<ChangeBadge change={m.change} /></Link>)}
        {node.endpoints?.map((endpoint, i) =>
          <Link key={i} onClick={() => navigate({ node, endpoint })}>{routeName(endpoint)}<ChangeBadge change={endpoint.change} /></Link>)}
      </DetailSection>}
      {!!node.functions?.length && <DetailSection title={`Functions & methods (${node.functions.length})`} value="methods">
        <DetailSections type="multiple" className="arch-group">
          {node.functions.map(fn => <DetailSection key={fn.id} title={<span className="font-mono">{fn.name}<ChangeBadge change={fn.change} /></span>} value={fn.id}>
            <Implementation method={fn} />
          </DetailSection>)}
        </DetailSections>
      </DetailSection>}
      <Fields title="Input" data={node.input} />
      <Fields title="Output" data={node.output} />
      {links.length > 0 && <DetailSection title="Dependencies" value="links">
        {links.map((m, i) => {
          const outgoing = m.from === node.id
          const peer = view.nodes.find(n => n.id === (outgoing ? m.to : m.from))!
          return <Link key={i} onClick={() => navigate({ messages: [m] })}>
            {outgoing ? '→ ' : '← '}{peer.name} · {m.label}<ChangeBadge change={m.change} />
          </Link>
        })}
      </DetailSection>}
      <Fields title="Configuration" data={node.configuration} />
      <References notes={node} />
      {related.length > 0 && <DetailSection title="Related workflows" value="related">
        {related.map(flow => <Link key={flow.id} onClick={() => { location.hash = 'workflow=' + flow.id }}>{flow.name}<ChangeBadge change={flow.change} /></Link>)}
      </DetailSection>}
    </DetailSections>
  </>
}

export function Inspector({ view, nodes, flows, pages, close, back, navigate, drill, symbol, compact }: {
  view: View; nodes: Map<string, Component>; flows: Workflow[]; pages: Selection[]
  close: () => void; back: () => void; navigate: Navigate; drill: (node: Component) => void
  symbol: (node: Component) => ReactNode; compact: boolean
}) {
  const page = pages.at(-1)!
  const closeButton = useRef<HTMLButtonElement>(null)
  useLayoutEffect(() => {
    closeButton.current?.focus({ preventScroll: true })
  }, [page])
  let key: string, title: string, label: string, content: ReactNode
  if ('control' in page) {
    key = page.occurrence
    title = page.control
    label = 'Evidence'
    content = <Evidence {...page} />
  } else if ('node' in page) {
    const { node, method, endpoint } = page
    key = 'component:' + node.id
    title = method?.name ?? (endpoint ? routeName(endpoint) : node.name)
    label = [method ? 'Function' : endpoint ? 'Endpoint' : 'Component', changeText((method ?? endpoint ?? node).change)].filter(Boolean).join(' · ')
    content = method || endpoint ? <>
      <Link onClick={() => navigate({ node })}>{node.name}</Link>
      {method ? <Implementation method={method} /> : <Operation details={endpoint!} target={node} navigate={navigate} />}
    </> : <ComponentDetails node={node} view={view} flows={flows} navigate={navigate} drill={() => drill(node)} />
  } else {
    const { messages, step, occurrence, workflow } = page
    const from = nodes.get(messages[0].from)!, to = nodes.get(messages[0].to)!
    key = occurrence ?? 'edge:' + view.connections.indexOf(messages[0])
    label = step ? 'Workflow step ' + step : workflow ? 'Interaction · ' + occurrence : 'Connection'
    title = from.name + ' → ' + to.name
    content = <>
      <List aria-label="Connection endpoints" className="mb-1">
        <EndpointRow side="from" name={from.name} icon={symbol(from)} onClick={() => navigate({ node: from })} />
        <EndpointRow side="to" name={to.name} icon={symbol(to)} onClick={() => navigate({ node: to })} />
      </List>
      <DetailSections type="multiple" defaultValue={['0']}>
        {messages.map((m, i) => !m.details && !m.description && !m.branch && !m.condition && !m.evidence?.length
          ? <p key={i}>{m.label}<ChangeBadge change={m.change} /></p>
          : <DetailSection key={i} value={String(i)} title={<span>{m.label}<ChangeBadge change={m.change} />
          {m.details && routeName(m.details) && <code>{routeName(m.details)}</code>}</span>}>
          <Evidence {...m} />
          {m.branch && <p>Branch · {m.branch}</p>}
          {m.condition && <p>Condition · {m.condition}</p>}
          {m.description && <p>{m.description}</p>}
          {m.details && <Operation details={m.details} target={to} navigate={navigate} />}
        </DetailSection>)}
      </DetailSections>
    </>
  }
  return <Dock kind="inspector">{(present, resizable) =>
    <Dialog modal={compact} open={present} onOpenChange={open => { if (!open) close() }}>
      <RadixDialog.Content id="arch-inspector" aria-describedby={undefined} className={inspectorStyles.dialog}
        onOpenAutoFocus={event => { event.preventDefault(); closeButton.current?.focus({ preventScroll: true }) }}
        onCloseAutoFocus={event => event.preventDefault()}
        onEscapeKeyDown={event => {
          if (document.getElementById('search-toggle')?.getAttribute('aria-expanded') === 'true') event.preventDefault()
        }}
        onInteractOutside={event => { if (!compact) event.preventDefault() }}>
        {!compact && resizable && <ResizeHandle axis="width" label="Resize inspector" panelId="arch-inspector" />}
        <InspectorHeader title={title} label={label} icon={'node' in page && symbol(page.node)} back={pages.length > 1 ? back : undefined} closeButton={closeButton} />
        <div className={'arch-details ' + inspectorStyles.body} key={pages.length + key}>
          {'node' in page && page.vertex && <Evidence {...page.vertex} />}
          {content}
        </div>
      </RadixDialog.Content>
    </Dialog>}
  </Dock>
}
