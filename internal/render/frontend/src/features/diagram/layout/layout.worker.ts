import type { LayoutRequest, LayoutResponse } from './layout-client.ts'
import { layoutDiagram } from './elk-layout.ts'

self.onmessage = async ({ data }: MessageEvent<LayoutRequest>) => {
  const { view, widths, direction } = data
  let response: LayoutResponse
  try {
    response = { layout: await layoutDiagram(view, (text) => widths.get(text) ?? 0, direction) }
  } catch (error) {
    response = { error: error instanceof Error ? error.message : 'Diagram layout failed' }
  }
  self.postMessage(response)
}
