import type { RefObject } from 'react'
import type { GraphView, Hierarchy } from '../../lib/graph.types'
import type { Scene } from './layout/layout-model'

import { useEffect, useMemo, useRef, useState } from 'react'
import { edgeCaption } from '../../lib/graph-projection'
import { edgeCaptionFontSize } from './layout/dimensions'
import { createLayoutClient } from './layout/layout-client'
import LayoutWorker from './layout/layout.worker.ts?worker&inline'
import { revealInPlace, type LayoutAnchor } from './layout/scene-motion.ts'
import { useSceneMotion } from './use-scene-motion'

export const useDiagramLayout = (tree: Hierarchy, current: GraphView, context: GraphView, liftedId: string | undefined, anchor: RefObject<LayoutAnchor | null>, workflow: boolean) => {
  const [result, setResult] = useState<{ current: GraphView; scene?: Scene; fixed?: boolean; workflow?: boolean; failed?: boolean }>()
  const [attempt, setAttempt] = useState(0)
  const contextScene = useRef<Scene>(undefined)
  const client = useMemo(() => createLayoutClient(() => new LayoutWorker()), [])
  const measureText = useMemo(() => {
    const context = document.createElement('canvas').getContext('2d')
    if (!context) return (text: string) => text.length * (edgeCaptionFontSize / 2)
    context.font = `${edgeCaptionFontSize}px ${getComputedStyle(document.documentElement).fontFamily}`
    return (text: string) => context.measureText(text).width
  }, [])
  const { scene, moveCard, settled } = useSceneMotion(result?.scene, anchor, measureText, result?.fixed, result?.workflow)

  useEffect(() => () => client.dispose(), [client])

  useEffect(() => {
    const controller = new AbortController()
    const { signal } = controller
    const layout = (view: GraphView, direction: 'DOWN' | 'RIGHT' = 'RIGHT') => {
      signal.throwIfAborted()
      const captions = new Set(view.edges.map(edgeCaption))
      const widths = new Map([...captions].map((text) => [text, measureText(text)]))
      return client.layout({ view, widths, direction }, signal)
    }
    if (settled.current?.current === context) contextScene.current = settled.current
    const base = contextScene.current?.current === context ? contextScene.current : undefined
    const resolve = async () => {
      if (current === context && base) return { scene: base, fixed: true }
      if (liftedId) {
        const reference = base ?? { tree, current: context, ...await layout(context) }
        signal.throwIfAborted()
        contextScene.current = reference
        const lifted = revealInPlace(reference, current, liftedId, measureText)
        if (lifted) return { scene: lifted, fixed: true }
      }
      return { scene: { tree, current, ...await layout(current, workflow ? 'DOWN' : 'RIGHT') } }
    }
    resolve().then(
      (resolved) => {
        if (!signal.aborted) setResult({ current, workflow, ...resolved })
      },
      () => {
        if (!signal.aborted) setResult((previous) => ({ current, scene: previous?.scene, failed: true }))
      },
    )
    return () => controller.abort()
  }, [attempt, client, tree, current, context, liftedId, measureText, settled, workflow])

  const layoutPending = result?.current !== current
  const retryLayout = () => {
    setResult(undefined)
    setAttempt((previous) => previous + 1)
  }
  return { scene, moveCard, layoutPending, layoutFailed: !layoutPending && Boolean(result?.failed), retryLayout }
}
