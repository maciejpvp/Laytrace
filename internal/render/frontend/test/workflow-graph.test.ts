import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import { workflows, type Diagram } from '../src/features/architecture/model.ts'
import { lower, workflowScene } from '../src/features/architecture/workflow.ts'

const example = (name: string): Diagram => JSON.parse(readFileSync(new URL('../../../../docs/examples/' + name + '.json', import.meta.url), 'utf8'))
test('reused actions retain independent conditions, directed replies and paths', () => {
  const doc = example('payment-api')
  const [flow] = workflows(doc)
  const scene = workflowScene(flow, new Map(doc.nodes.map(n => [n.id, n])))
  const interactions = scene.edges.filter(e => e.messages.length)
  assert.deepEqual(interactions.map(e => e.messages[0].label), ['Submit order', 'Create payment', 'Authorize charge',
    'Authorize charge', 'Authorization result', 'Save result', '201 Created', '402 Declined', 'Display result'])
  assert.notEqual(interactions[2].occurrence, interactions[3].occurrence)
  assert.doesNotMatch(interactions[2].label, /timeout/)
  assert.match(interactions[3].label, /timeout/)
  assert.equal(scene.nodes.find(n => n.id === interactions[4].to)?.component, 'payment')
  assert.deepEqual(scene.edges.filter(e => e.to === 'checkout:merge5').map(e => e.from), ['checkout:7:to', 'checkout:8:to'])
})
test('terminal arms cannot continue into sibling', () => {
  const [flow] = workflows(example('architecture.example'))
  const { vertices, transitions } = lower(flow)
  assert.equal(vertices.filter(v => v.kind === 'end').length, 2)
  assert.deepEqual(transitions.filter(t => t.to.startsWith('end')).map(t => t.from), ['5', '10'])
})

test('legacy removed calls stay visible without breaking active paths or branch outcomes', () => {
  const doc: Diagram = { schemaVersion: 1, title: 'Changes', nodes: [{ id: 'app', name: 'App' }],
    connections: [{ id: 'old', from: 'app', to: 'app', label: 'Before', change: 'deleted' }],
    workflows: [{ id: 'run', name: 'Run', steps: [
      { operation: 'old' },
      { decision: 'Retry?', yes: [{ operation: 'old' }, { from: 'app', to: 'app', label: 'Retry' }], no: [{ operation: 'old' }] },
    ] }] }
  const graph = workflowScene(workflows(doc)[0], new Map([['app', doc.nodes[0]]]))
  const active = graph.edges.filter(e => e.change !== 'deleted')
  assert.equal(graph.edges.length - active.length, 3)
  assert.deepEqual(active.map(e => [e.from, e.to, e.label]), [
    ['run:start','run:decision1',''], ['run:decision1','run:3','yes'],
    ['run:decision1','run:end4','no'], ['run:3:to','run:end3',''], ['run:3','run:3:to','Retry'],
  ])
})
test('parallel siblings are connected only by the explicit join, even with repeated self calls', () => {
  const doc: Diagram = { schemaVersion: 2, views: [], title: 'Tasks', defaultView: 'workflow:jobs',
    nodes: [{ id: 'api', name: 'API' }], connections: [{ id: 'save', from: 'api', to: 'api', label: 'Save' }],
    workflows: [{ id: 'jobs', name: 'Jobs', vertices: [
      { id: 'start', kind: 'start' }, { id: 'split', kind: 'fork' },
      { id: 'a', kind: 'interaction', operation: 'save' }, { id: 'b', kind: 'interaction', operation: 'save' },
      { id: 'join', kind: 'join', sync: 'all' }, { id: 'end', kind: 'end' },
    ], transitions: [['start','split'], ['split','a'], ['split','b'], ['a','join'], ['b','join'], ['join','end']]
      .map(([from, to]) => ({ id: from + to, from, to })) }],
  }
  const scene = workflowScene(workflows(doc)[0], new Map([['api', doc.nodes[0]]]))
  assert.deepEqual(scene.edges.filter(e => e.kind === 'control').map(e => e.to),
    ['jobs:split','jobs:a','jobs:b','jobs:join','jobs:join','jobs:end'])
  assert.equal(scene.nodes.filter(n => n.component === 'api').length, 4)
})

test('multi-way dispatch retries duplicates, merges writes and terminates errors', () => {
  const doc: Diagram = JSON.parse(readFileSync(new URL('../../../../testdata/diagram/events.json', import.meta.url), 'utf8'))
  const graph = workflowScene(workflows(doc)[0], new Map(doc.nodes.map(n => [n.id, n])))
  const exits = (id: string) => graph.edges.filter(e => e.from === 'receive:' + id).map(e => [e.label, e.to])
  assert.deepEqual(exits('kind'), [['Order','receive:seen'],['Refund','receive:reverse'],['Stop','receive:halt'],['Other','receive:error']])
  assert.deepEqual(exits('duplicate'), [['Retry · Duplicate','receive:next'],['New','receive:save']])
  assert.deepEqual(exits('save:to'), exits('reverse:to'))
  assert.deepEqual(exits('merged'), [['Then','receive:publish']])
  assert.deepEqual(exits('publish'), [['Async · Recorded','receive:publish:to']])
  for (const id of ['halt','error','done']) assert.deepEqual(exits(id), [])
  assert.equal(graph.nodes.filter(node => node.component === 'journal').length, 3)
})
