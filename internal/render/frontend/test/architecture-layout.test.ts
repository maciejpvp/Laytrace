import { test } from 'node:test'
import assert from 'node:assert/strict'
import { layoutArchitecture, type ArchitectureRequest } from '../src/features/architecture/graph-layout.ts'

const node = (id: string, parent?: string, kind = 'component') => ({ id, parent, kind, width: 218, height: 84 })
const edge = (from: string, to: string, label: string) => ({ from, to, label, width: 120, height: 30 })
const base = { kind: 'architecture', direction: 'RIGHT', aspect: 1.8, workflow: false } as const

async function check(request: ArchitectureRequest) {
  const result = await layoutArchitecture(request)
  assert.deepEqual(result, await layoutArchitecture(request))
  const { layout, routes } = result
  assert.equal(layout.positions.size, request.nodes.length)
  const boxes = request.nodes.map(({ id, kind, height }) => {
    const box = layout.positions.get(id)!
    return kind === 'boundary' ? { ...box, height } : box
  })
  for (const [i, { from, to, label, width, height }] of request.edges.entries()) {
    const route = routes[i]!
    assert.equal(route.label?.text, label)
    const { left: x, top: y } = route.label!.style
    assert.ok(x >= layout.left! && x + width <= layout.left! + layout.width)
    assert.ok(y >= layout.top! && y + height <= layout.top! + layout.height)
    for (const b of boxes) assert.ok(x + width <= b.x || b.x + b.width <= x || y + height <= b.y || b.y + b.height <= y)
    boxes.push({ x, y, width, height, depth: 0 })
    for (const [id, point] of [[from, route.points[0]], [to, route.points.at(-1)!]] as const) {
      const box = layout.positions.get(id)!
      assert.ok(point.x >= box.x - .01 && point.x <= box.x + box.width + .01)
      assert.ok(point.y >= box.y - .01 && point.y <= box.y + box.height + .01)
    }
  }
  return result
}

test('compound boundaries, reverse calls and self loops preserve measured labels', async () => {
  const result = await check({
    ...base,
    nodes: [node('client'), node('k', undefined, 'boundary'), node('g', 'k', 'boundary'), node('api', 'g')],
    edges: [edge('client', 'api', 'Request'), edge('api', 'client', 'Reply'), edge('api', 'api', 'Validate')],
  })
  assert.equal(result.layout.positions.get('api')!.depth, 2)
})

test('legacy exports keep separate multiline labels for repeated self calls', async () => {
  const labels = ['Validate incoming request', 'Check payment method', 'Calculate payment total', 'Verify account balance', 'Record payment result']
  for (const count of [2, 3, 5]) await check({
    ...base, nodes: [{ ...node('api'), width: 176, height: 66 }],
    edges: labels.slice(0, count).map(label => ({ ...edge('api', 'api', label), width: 154, height: 38 })),
  })
})

test('parallel calls leave room for every 12px arrowhead on compact cards', async () => {
  const { routes } = await check({
    ...base, compact: true, nodes: ['client', 'api'].map(id => ({ ...node(id), height: 40 })),
    edges: Array.from({ length: 8 }, (_, i) => edge('client', 'api', 'Request ' + i)),
  })
  const tips = routes.map(route => route!.points.at(-1)!)
  for (const [i, a] of tips.entries()) {
    for (const b of tips.slice(i + 1)) assert.ok(Math.hypot(a.x - b.x, a.y - b.y) >= 12)
  }
})

test('decision outcomes, parallel branches, joins and retries have complete paths', async () => {
  await check({
    ...base, workflow: true,
    nodes: [node('start'), node('d', undefined, 'decision'), node('a'), node('b'), node('join'), node('end')],
    edges: [edge('start', 'd', 'Begin'), edge('d', 'a', 'OK'), edge('d', 'b', 'Rejected'),
      edge('a', 'join', 'Reply'), edge('b', 'join', 'Reply'), edge('join', 'end', 'Done'),
      { ...edge('join', 'd', 'Try again'), retry: true }],
  })
})

test('long workflows wrap into compact rows without dropping labels', async () => {
  const ids = Array.from({ length: 28 }, (_, i) => String(i))
  const { layout } = await check({
    ...base, workflow: true, nodes: ids.map(id => node(id)),
    edges: ids.slice(1).map((id, i) => edge(ids[i], id, 'Write')),
  })
  assert.ok(layout.width < 4000 && layout.height < 3000)
})

test('replies keep authored endpoints while the request initiator leads', async () => {
  const { layout, routes } = await check({
    ...base,
    nodes: [node('client'), node('provider'), node('api')],
    edges: [edge('client', 'provider', 'Authenticate'), { ...edge('provider', 'client', 'Token'), reply: true },
      { ...edge('client', 'api', 'Submit'), primary: true }],
  })
  assert.ok(layout.positions.get('client')!.x < layout.positions.get('provider')!.x)
  assert.ok(routes[1]!.points.at(-1)!.x < routes[1]!.points[0].x)
})

test('compact exports fold chains while retaining request and reply directions', async () => {
  const ids = ['client', 'gateway', 'api', 'engine', 'worker', 'store', 'archive', 'backup']
  const { layout } = await check({
    ...base, compact: true, nodes: ids.map(id => node(id)),
    edges: [...ids.slice(1).map((id, i) => edge(ids[i], id, 'Write')),
      { ...edge('gateway', 'client', 'Reply'), reply: true }],
  })
  assert.ok(layout.width < ids.length * node('client').width)
})
