import { GitBranch } from 'lucide-react'
import { participants, type Workflow, type Message } from './model'
import type { Presentation } from './architecture'

export function Sequence({ flow, card, inspect, nodes }: Presentation & { flow: Workflow }) {
  const ids = participants(flow)
  const column = 214
  const center = (id: string) => (ids.indexOf(id) + .5) * column
  let number = 0
  function message({ from, to, label, description }: Message) {
    const start = center(from), end = center(to)
    const span = Math.abs(end - start)
    const title = nodes.get(from)!.name + ' → ' + nodes.get(to)!.name
    number++
    return <button key={number} className="arch-message" aria-label={number + '. ' + title + ' · ' + label}
      onClick={() => inspect(title, [label, description].filter(Boolean).join('\n'))}
      style={{ left: Math.min(start, end) + span / 2, width: Math.max(column - 12, span + 100) }}>
      <span><b>{number}</b>{label}</span>
      <i className={start === end ? 'loop' : start > end ? 'back' : ''} style={{ width: span || 40 }} />
    </button>
  }
  return <section data-layout="sequence" style={{ width: ids.length * column }}>
    <div className="arch-people">{ids.map(card)}</div>
    {ids.map(id => <div key={id} className="arch-life" style={{ left: center(id) }} />)}
    {flow.steps.map((step, index) => {
      if (!('decision' in step)) return message(step)
      const terminal = index === flow.steps.length - 1
      return <section className="arch-decision" key={'decision' + index}>
        <h2><GitBranch size={18} />{step.decision}</h2>
        {(['yes', 'no'] as const).map(branch =>
          <section key={branch} data-branch={branch}>
            <h3>{branch === 'yes' ? 'Yes' : 'No'}{terminal && <span>End after step {number + step[branch].length}</span>}</h3>
            {step[branch].map(message)}
          </section>)}
      </section>
    })}
  </section>
}
