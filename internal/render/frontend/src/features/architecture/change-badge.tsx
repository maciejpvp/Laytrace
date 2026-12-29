import { pipePaint } from '../diagram/connection-paint'
import { changeKind, changeText, type Status } from './model'

export function ChangeBadge({ change }: Status) {
  return change && <span className={`change-${changeKind[change]} mx-1 inline-block shrink-0 text-[11px] font-medium`}>{changeText(change)}</span>
}

export function connectionPaint(change: Status['change'], forward = true) {
  const base = forward ? pipePaint.triggers : pipePaint.connects_to
  if (!change || changeKind[change] === 'unchanged') return base
  const stroke = `var(--card-${changeKind[change]})`
  return {
    wire: { ...base.wire, stroke, strokeOpacity: 1, strokeDasharray: change === 'deleted' ? '6 4' : undefined },
    underlay: base.underlay?.filter(layer => layer.className.includes('pipe-shadow')),
  }
}
