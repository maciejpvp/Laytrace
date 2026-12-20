import { usePresence } from 'motion/react'
import { useLayoutEffect, useRef, useState } from 'react'
import type { ReactNode } from 'react'

export function Dock({ kind, maximized = false, children }: {
  kind: 'inspector' | 'cost'
  maximized?: boolean
  children: (present: boolean, resizable: boolean) => ReactNode
}) {
  const [present, remove] = usePresence()
  const slot = useRef<HTMLDivElement>(null)
  const [settled, setSettled] = useState(false)

  useLayoutEffect(() => {
    // Let CSS resize the canvas once per frame, outside React Flow's resize callbacks.
    let active = true
    setSettled(false)
    Promise.allSettled(slot.current!.getAnimations().map(animation => animation.finished)).then(() => {
      if (!active) return
      if (present) setSettled(true)
      else remove()
    })
    return () => { active = false }
  }, [present, maximized, remove])

  return (
    <div ref={slot} className={`report-${kind}-slot`} inert={!present} data-maximized={maximized}>
      {children(present, present && !maximized && settled)}
    </div>
  )
}
