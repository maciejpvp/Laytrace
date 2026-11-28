import assert from 'node:assert/strict'
import { test } from 'node:test'
import { createLayoutClient } from '../src/features/diagram/layout/layout-client.ts'
import type { LayoutRequest, LayoutResponse } from '../src/features/diagram/layout/layout-client.ts'
import type { DiagramLayout } from '../src/features/diagram/layout/layout-model.ts'

class FakeWorker {
  sent: LayoutRequest[] = []
  onmessage?: (event: { data: LayoutResponse }) => void
  onerror?: () => void
  terminated = false

  postMessage(request: LayoutRequest) {
    this.sent.push(request)
  }

  terminate() {
    this.terminated = true
  }
}

const request: LayoutRequest = {
  view: { items: new Map(), edges: [], roots: [], representatives: new Map() },
  widths: new Map(),
  direction: 'RIGHT',
}
const layout: DiagramLayout = { layout: { width: 0, height: 0, positions: new Map() }, routes: [] }

test('keeps only the latest waiting layout and discards a canceled result', async () => {
  const worker = new FakeWorker()
  const client = createLayoutClient(() => worker as unknown as Worker)
  const first = new AbortController()
  const active = client.layout(request, first.signal)
  const outdated = client.layout(request, new AbortController().signal)
  const latest = client.layout({ ...request, direction: 'DOWN' }, new AbortController().signal)
  first.abort()
  await assert.rejects(outdated, { name: 'AbortError' })
  assert.deepEqual(worker.sent.map(({ direction }) => direction), ['RIGHT'])

  worker.onmessage?.({ data: { layout } })
  await assert.rejects(active, { name: 'AbortError' })
  assert.deepEqual(worker.sent.map(({ direction }) => direction), ['RIGHT', 'DOWN'])
  worker.onmessage?.({ data: { layout } })
  assert.deepEqual(await latest, layout)
  client.dispose()
  assert.ok(worker.terminated)
})

test('rejects queued layouts when a worker fails and starts a replacement on demand', async () => {
  const workers: FakeWorker[] = []
  const client = createLayoutClient(() => {
    const worker = new FakeWorker()
    workers.push(worker)
    return worker as unknown as Worker
  })
  const signal = new AbortController().signal
  const active = client.layout(request, signal)
  const pending = client.layout(request, signal)
  workers[0].onerror?.()
  await Promise.all([assert.rejects(active, /worker failed/), assert.rejects(pending, /worker failed/)])
  assert.ok(workers[0].terminated)

  const latest = client.layout(request, signal)
  workers[1].onmessage?.({ data: { layout } })
  assert.deepEqual(await latest, layout)
  client.dispose()
})
