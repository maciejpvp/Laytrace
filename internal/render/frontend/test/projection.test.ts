import assert from 'node:assert/strict'
import { test } from 'node:test'
import { readFileSync } from 'node:fs'
import { workflowScene } from '../src/features/architecture/workflow.ts'
import { comparisonNotice, prepareView, search, workflows, type Diagram, type Scope } from '../src/features/architecture/model.ts'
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

test('a collapsed empty parent retains descendants, qualifications and history', () => {
  const nested = { ...scope, groups: [
    { id: 'inner', name: 'Inner', parent: 'outer', kind: 'logical', members: ['b','c'] },
    { id: 'outer', name: 'Outer', kind: 'logical', members: [] },
  ] }
  const scene = project({ ...doc, connections: [doc.connections[0], {
    ...doc.connections[1], change: 'deleted', evidence: [{ file: 'service.go', basis: 'inferred', reason: 'implicit' }],
  }] }, nested, new Set(['outer']))
  assert.equal(scene.groups.length, 0)
  assert.equal(scene.edges[0].to, 'group:outer')
  assert.match(scene.nodes.at(-1)!.label, /2 members · 1 internal · inferred · − deleted/)
})

test('a deleted legacy handler is historical in dependencies, search, overview and workflow', () => {
  const legacy = prepareView<Diagram>({
    schemaVersion: 1, title: 'Changes',
    nodes: [{ id: 'api', name: 'API', functions: [{ id: 'old', name: 'old', change: 'deleted' }] }],
    connections: [{ from: 'api', to: 'api', label: 'Sign', details: { targetFunction: 'old' } }],
    workflows: [{ id: 'f', name: 'Flow', steps: [{ from: 'api', to: 'api', label: 'Verify', details: { targetFunction: 'old' } }] }],
  })
  assert.equal(legacy.connections[0].change, 'deleted')
  for (const query of ['Sign', 'Verify']) {
    const { selection } = search(legacy, query)[0]
    assert.ok('messages' in selection && selection.messages[0].change === 'deleted')
  }
  const scene = project(legacy)
  assert.equal(scene.edges[0].label, '− deleted · Sign')
  assert.equal(scene.edges[0].messages[0].change, 'deleted')
  const flow = workflowScene(workflows(legacy)[0], new Map([['api', legacy.nodes[0]]]))
  assert.deepEqual(flow.edges.filter(e => !e.change).map(e => [e.from, e.to]), [['f:start', 'f:end']])
})

test('identical resource names remain distinct even after narrowing to another scope', () => {
  const catalog = prepareView(doc)
  const view = locate(catalog, [], new URLSearchParams('view=group:app/stores')).view
  assert.deepEqual(project(view).nodes.map(n => n.label), ['Store · b', 'Store · c'])
  assert.equal(doc.nodes[1].name, 'Store')
})

test('baseline limitations include empty reviews and legacy detail-only changes', () => {
  assert.match(comparisonNotice(doc, [], { ...scope, kind: 'review' }), /No comparison baseline/)
  assert.equal(comparisonNotice(doc, [], scope), '')
  const old: Diagram = { schemaVersion: 1, title: 'Changes', nodes: [{ id: 'api', name: 'API' }], connections: [] }
  assert.equal(comparisonNotice(old, []), '')
  old.nodes[0].functions = [{ id: 'call', name: 'call', change: 'created' }]
  assert.match(comparisonNotice(old, []), /baseline unspecified/)
  delete old.nodes[0].functions
  old.nodes[0].endpoints = [{ endpoint: '/api', change: 'modified' }]
  assert.match(comparisonNotice(old, []), /baseline unspecified/)
  delete old.nodes[0].endpoints
  old.workflows = [{ id: 'flow', name: 'Flow', steps: [{ from: 'api', to: 'api', label: 'Save', change: 'modified' }] }]
  assert.match(comparisonNotice(old, workflows(old)), /baseline unspecified/)
})

test('workflow-only operation search and scoped details use the actual occurrence', () => {
  const evidence = [{ file: 'service.go', basis: 'inferred', reason: 'implicit' }]
  const catalog: Diagram = { ...doc, schemaVersion: 2, views: [], defaultView: 'workflow:lookup',
    workflows: [{ id: 'lookup', name: 'Lookup', vertices: [
      { id: 'start', kind: 'start' },
      { id: 'read', kind: 'interaction', label: 'On miss', operation: 'x', condition: 'cache enabled', change: 'modified', evidence },
      { id: 'end', kind: 'end' },
    ], transitions: [{ id: 's', from: 'start', to: 'read', evidence }, { id: 'e', from: 'read', to: 'end' }] }],
    comparison: { base: 'before', target: 'now', scope: 'Lookup' } }
  const flows = workflows(catalog)
  const view = locate(catalog, flows, new URLSearchParams()).view
  assert.deepEqual(view.nodes.map(n => n.id), ['a','b'])
  assert.equal(view.connections.length, 1)
  const { selection } = search(catalog, 'Load', flows)[0]
  assert.ok('messages' in selection)
  const scene = workflowScene(flows[0], new Map(catalog.nodes.map(n => [n.id, n])))
  const interaction = scene.edges.find(e => e.occurrence === selection.occurrence)!
  assert.equal(selection.messages[0], interaction.messages[0])
  assert.equal(selection.messages[0].change, 'modified')
  assert.deepEqual(selection.messages[0].evidence, evidence)
  assert.deepEqual(scene.edges[0].evidence, evidence)
  assert.match(interaction.label, /modified · inferred · On miss · Load · cache enabled/)
  assert.equal(catalog.connections[0].change, undefined)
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
