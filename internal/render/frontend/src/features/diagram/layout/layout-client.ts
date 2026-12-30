import type { ArchitectureRequest } from '../../architecture/graph-layout.ts'
import type { GraphView } from '../../../lib/graph.types.ts'
import type { DiagramLayout } from './layout-model.ts'

export type LayoutRequest = ArchitectureRequest | {
  kind?: never
  view: GraphView
  widths: Map<string, number>
  direction: 'DOWN' | 'RIGHT'
}

export type LayoutResponse = { layout: DiagramLayout } | { error: string }

type Job = {
  request: LayoutRequest
  signal: AbortSignal
  resolve: (layout: DiagramLayout) => void
  reject: (error: unknown) => void
}

const superseded = () => new DOMException('Layout superseded', 'AbortError')

export const createLayoutClient = (createWorker: () => Worker) => {
  let worker: Worker | undefined
  let running: Job | undefined
  let pending: Job | undefined

  const stopWorker = (reason: unknown) => {
    worker?.terminate()
    worker = undefined
    running?.reject(reason)
    pending?.reject(reason)
    running = pending = undefined
  }

  const dispatch = () => {
    if (running || !pending) return
    const job = pending
    pending = undefined
    if (job.signal.aborted) {
      job.reject(job.signal.reason)
      return
    }
    running = job
    try {
      if (!worker) {
        const instance = createWorker()
        worker = instance
        instance.onmessage = ({ data }: MessageEvent<LayoutResponse>) => {
          if (worker !== instance || !running) return
          const finished = running
          running = undefined
          if (finished.signal.aborted) finished.reject(finished.signal.reason)
          else if ('error' in data) finished.reject(new Error(data.error))
          else finished.resolve(data.layout)
          dispatch()
        }
        instance.onerror = instance.onmessageerror = () => {
          if (worker === instance) stopWorker(new Error('Diagram layout worker failed'))
        }
      }
      worker.postMessage(job.request)
    } catch (error) {
      stopWorker(error)
    }
  }

  return {
    layout: (request: LayoutRequest, signal: AbortSignal) =>
      new Promise<DiagramLayout>((resolve, reject) => {
        if (signal.aborted) {
          reject(signal.reason)
          return
        }
        pending?.reject(superseded())
        pending = { request, signal, resolve, reject }
        dispatch()
      }),
    dispose: () => stopWorker(superseded()),
  }
}
