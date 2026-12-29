import { GitBranch } from 'lucide-react'
import { Button } from '../../ui/button'
import { cn } from '../../lib/utils'
import { FlowPath } from '../diagram/flow-path'
import { ChangeBadge, connectionPaint } from './change-badge'
import { changeText, participants, type Workflow, type Message } from './model'
import type { Presentation } from './architecture'

export function Sequence({ flow, card, inspect, nodes, selected }: Presentation & { flow: Workflow }) {
  const ids = participants(flow)
  const column = 214
  const center = (id: string) => (ids.indexOf(id) + .5) * column
  let number = 0
  function message(call: Message) {
    const { from, to, label, condition } = call
    const start = center(from), end = center(to)
    const span = Math.abs(end - start)
    const title = nodes.get(from)!.name + ' → ' + nodes.get(to)!.name
    const step = ++number
    const forward = start < end
    const { wire, underlay, stream } = connectionPaint(call.change, forward)
    const path = span ? forward ? 'M0 6H' + (span - 6) : 'M' + span + ' 6H6' : 'M0 6H36V20H6'
    return <Button unstyled key={number} className="arch-message relative block -translate-x-1/2 cursor-pointer py-1 text-center text-xs focus-visible:ring-2 focus-visible:ring-ring" aria-label={number + '. ' + title + ' · ' + [label, changeText(call.change), condition].filter(Boolean).join(' · ')}
      aria-pressed={!!selected && 'messages' in selected && selected.step === step}
      onClick={() => inspect({ step, messages: [call] })}
      style={{ left: Math.min(start, end) + span / 2, width: Math.max(column - 12, span + 100) }}>
      <span className="inline-block rounded-sm bg-background px-1.5 py-0.5">
        <b className="mr-1.5 text-[11px] font-semibold text-primary tabular-nums">{number}</b>{label}<ChangeBadge change={call.change} />
        {condition && <span className="block text-[11px] text-muted-foreground">{condition}</span>}
      </span>
      <svg width={span || 40} height={span ? 12 : 26} className={cn('overflow-visible', span ? 'mx-auto' : 'ml-[50%]')} aria-hidden>
        <FlowPath path={path} style={wire} underlay={underlay} stream={stream} interactionWidth={0} />
        <path d={forward ? 'M-8 2L0 6L-8 10Z' : 'M8 2L0 6L8 10Z'} fill={wire.stroke}
          transform={forward ? 'translate(' + span + ' 0)' : span ? undefined : 'translate(0 14)'} />
      </svg>
    </Button>
  }
  return <section data-layout="sequence" style={{ width: ids.length * column }}>
    <div className="arch-people mb-3 flex h-[94px]">{ids.map(card)}</div>
    {ids.map(id => <div key={id} className="absolute inset-y-0 -z-10 border-l border-dashed border-control-border" style={{ left: center(id) }} />)}
    {flow.steps.map((step, index) => {
      if (!('decision' in step)) return message(step)
      const terminal = index === flow.steps.length - 1
      return <section className="my-3 overflow-hidden rounded-lg border border-input text-xs" key={'decision' + index}>
        <h2 className="flex items-center gap-2 bg-card px-3 py-2 font-semibold"><GitBranch size={15} />{step.decision}</h2>
        {(['yes', 'no'] as const).map(branch =>
          <section key={branch} data-branch={branch} className="border-t pb-1">
            <h3 className="flex gap-2 bg-muted px-3 py-1 font-medium">{branch === 'yes' ? 'Yes' : 'No'}{terminal && <span className="text-muted-foreground">End after step {number + step[branch].length}</span>}</h3>
            {step[branch].map(message)}
          </section>)}
      </section>
    })}
  </section>
}
