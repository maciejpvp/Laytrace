import { layoutArchitecture } from '../../architecture/graph-layout.ts'
import type { LayoutRequest, LayoutResponse } from './layout-client.ts'
import { layoutDiagram } from './elk-layout.ts'

self.onmessage = async ({ data }: MessageEvent<LayoutRequest>) => {
  let response: LayoutResponse
  try {
    response = { layout: data.kind === 'architecture' ? await layoutArchitecture(data)
      : await layoutDiagram(data.view, (text) => data.widths.get(text) ?? 0, data.direction) }
  } catch (error) {
    response = { error: error instanceof Error ? error.message : 'Diagram layout failed' }
  }
  self.postMessage(response)
}
