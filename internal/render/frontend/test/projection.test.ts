import assert from 'node:assert/strict'
import { test } from 'node:test'
import { readFileSync } from 'node:fs'
import { workflowScene } from '../src/features/architecture/workflow.ts'
import { workflows, type Diagram, type Scope } from '../src/features/architecture/model.ts'
import { locate, project } from '../src/features/architecture/projection.ts'

const scope: Scope = { id: 'app', kind: 'application', name: 'App', nodes: ['a','b','c','d'], connections: ['x','y'],
  groups: [{ id: 'a', kind: 'physical', name: 'Cluster', members: ['b'] },
    { id: 'stores', parent: 'a', kind: 'logical', name: 'Stores', members: ['c'] }] }
const doc: Diagram = { schemaVersion: 2, title: 'Demo', views: [scope], workflows: [], defaultView: 'view:app',
  nodes: scope.nodes.map(id => ({ id, name: 'Store', identifiers: [id] })),
  connections: [{ id: 'x', from: 'a', to: 'b', label: 'Load' }, { id: 'y', from: 'b', to: 'c', label: 'Fetch' }] }
test('nested collapse preserves source identity and original boundary messages', () => {
  const scene = project(doc, scope, new Set(['a','stores']))
  assert.deepEqual(scene.nodes.map(n => n.id), ['a','d','group:a'])
  assert.equal(scene.edges[0].messages[0], doc.connections[0])
  assert.match(scene.nodes[2].label, /1 internal/)
  assert.equal(project(doc, scope, new Set(['stores'])).edges[1].to, 'group:stores')
  assert.deepEqual(project(doc, scope).edges.flatMap(e => e.messages), doc.connections)
})
test('group focus includes external endpoint and bad hashes diagnose partial or conflicting targets', () => {
  const resolve = (hash: string) => locate(doc, [], new URLSearchParams(hash))
  assert.deepEqual(resolve('view=group%3Aapp%2Fstores').view.nodes.map(n => n.id), ['b','c'])
  for (const hash of ['view=group:app/stores/x','workflow=none','component=a','view=view:app&workflow=x']) {
    assert.equal(resolve(hash).invalid, true)
    assert.equal(resolve(hash).selector, 'view:app')
  }
})

test('review keeps history distinct, omits unrelated workers and links to full current behavior', () => {
  const cache: Diagram = JSON.parse(readFileSync(new URL('../../../../testdata/diagram/cache.json', import.meta.url), 'utf8'))
  const flows = workflows(cache)
  const review = locate(cache, flows, new URLSearchParams())
  assert.equal(review.scope?.kind, 'review')
  const scene = project(review.view, review.scope)
  assert.deepEqual(scene.nodes.map(n => n.id), ['lookup', 'cache', 'db'])
  assert.deepEqual(scene.edges.filter(e => e.to === 'db').map(e => e.change), ['deleted','modified'])
  const full = locate(cache, flows, new URLSearchParams('view=view:app'))
  assert.ok(full.view.nodes.some(n => n.id === 'payment'))
  assert.ok(full.view.connections.every(c => c.change !== 'deleted'))
  const graph = workflowScene(flows[0], new Map(cache.nodes.map(n => [n.id, n])))
  assert.deepEqual(graph.edges.filter(e => e.from === 'lookup:hit').map(e => e.to), ['lookup:cached','lookup:miss'])
  assert.ok(!graph.edges.some(e => e.from === 'lookup:cached' || e.change === 'deleted'))
  assert.equal(graph.edges.filter(e => e.label.includes('Read on miss')).length, 1)
  assert.ok(workflowScene({ ...flows[0], change: 'deleted' }, new Map(cache.nodes.map(n => [n.id, n])))
    .edges.every(e => e.change === 'deleted'))
})

test('old component paths and typed overview selectors resolve exactly and keep local IDs', () => {
  const inner = { nodes: [{ id: 'a', name: 'Local' }], connections: [] }
  const doc: Diagram = { schemaVersion: 1, title: 'Nested', connections: [],
    nodes: [{ id: 'a', name: 'Root', internals: { nodes: [{ id: 'a', name: 'Child', internals: inner }], connections: [] } }] }
  const resolve = (hash: string) => locate(doc, [], new URLSearchParams(hash))
  assert.equal(resolve('component=a/a').catalog, inner)
  assert.equal(resolve('view=component%3Aa%2Fa').catalog, inner)
  assert.equal(resolve('component=a/a/a').invalid, true)
  assert.equal(resolve('view=view:overview').invalid, undefined)
  assert.equal(resolve('group=app/a').invalid, true)
})

test('legacy payment bundles sync and unqualified calls, keeping events separate', () => {
  const doc: Diagram = JSON.parse(readFileSync(new URL('../../../../docs/examples/payment-api.json', import.meta.url), 'utf8'))
  const scene = project(doc)
  assert.equal(scene.edges.length, 4)
  assert.equal(scene.edges[1].label, '2 operations')
  doc.connections[1].details!.mode = 'async'
  assert.equal(project(doc).edges.length, 5)
})
