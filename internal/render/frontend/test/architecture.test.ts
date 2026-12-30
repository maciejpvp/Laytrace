import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import { interaction, overview, participants, search, workflows as resolve, type Diagram, type Workflow } from '../src/features/architecture/model.ts'

const fixture = new URL('../../../../docs/examples/architecture.example.json', import.meta.url)
const { workflows }: { workflows: Workflow[] } = JSON.parse(readFileSync(fixture, 'utf8'))

test('participant order follows first contact across both branches and replies', () => {
  assert.deepEqual(participants(workflows[0]), ['browser', 's3', 'ingest', 'vision', 'model', 'index'])
  assert.deepEqual(participants(workflows[1]), ['browser', 'api', 'search', 'model', 'index'])
})

const payment: Diagram & { schemaVersion: 1 } = JSON.parse(readFileSync(new URL('./payment-api.json', fixture), 'utf8'))

test('projected directed edges preserve authored operations with identical labels', () => {
  const [submit, create, refund] = payment.connections
  const connections = [submit, create, { ...refund, label: create.label }, { ...submit, from: 'api', to: 'web' }]
  const view = { ...payment, connections }
  const { graph } = overview(view)
  assert.equal(graph.edges.length, 3)
  const { operations } = overview(view, { ...graph, edges: graph.edges.reverse() })
  assert.deepEqual(operations[1].map(m => m.details?.targetFunction), ['create-payment', 'refund'])
  assert.deepEqual(operations[0], [connections[3]])
  assert.deepEqual(operations[2], [submit])
})

test('workflow references keep repeats, replies, branch order and per-call conditions', () => {
  const [flow] = resolve(payment)
  assert.deepEqual(participants(flow), ['web', 'api', 'payment', 'stripe', 'db'])
  const [, create, charge, retry, reply, branch, continuation] = flow.steps
  assert.ok('details' in create && 'label' in charge && 'label' in retry && 'label' in reply)
  assert.equal(create.details, payment.connections[1].details)
  assert.equal(charge.label, retry.label)
  assert.equal(charge.condition, undefined)
  assert.match(retry.condition!, /timeout/)
  assert.equal(reply.to, 'payment')
  assert.ok('decision' in branch && 'label' in continuation)
  assert.equal(branch.yes[0].to, 'db')
  assert.equal(branch.no[0].label, '402 Declined')
  assert.equal(continuation.to, 'web')
})

test('destination handler supplies the contract and provenance unless explicitly overridden', () => {
  const node = payment.nodes[2]
  const fn = node.functions![0]
  const details = payment.connections[1].details
  const d = interaction(node, details)
  assert.equal(d.handler, fn)
  assert.equal(d.request, fn.input)
  assert.equal(d.response, fn.output)
  assert.equal(d.source, fn.source)
  assert.equal(d.errors, fn.errors)
  assert.equal(interaction(node, { ...details, request: 'Envelope' }).request, 'Envelope')
  assert.deepEqual(interaction(node, { ...details, errors: {} }).errors, {})
  assert.equal(interaction(node, { ...details, source: '' }).source, '')
})

test('search resolves methods, inbound and standalone endpoints, and local component paths', () => {
  const result = search(payment, 'refundPayment')[0].selection
  assert.ok('node' in result && result.method?.id === 'refund')
  assert.equal(search(payment, 'post /payments')[0].name, 'POST /payments')
  assert.equal(search(payment, 'Refund payment').some(r => r.name === 'POST /payments/{id}/refunds'), true)
  const reply = search(payment, '402 Declined')[0].selection
  assert.ok('messages' in reply && reply.workflow === 'checkout' && reply.step === 8)
  assert.equal(search(payment, '/health')[0].name, 'GET /health')
  assert.equal(search(payment, 'Payment Repository')[0].path, 'payment')
})

test('search locates inline endpoints on a branch without duplicating reused operations', () => {
  const doc: Diagram = { ...payment, workflows: [{ id: 'check', name: 'Check', steps: [
    { operation: 'create' },
    { decision: 'Retry?', yes: [{ operation: 'create' }], no: [
      { from: 'api', to: 'web', label: 'Notify', condition: 'Subscribed', details: { endpoint: '/events' } },
    ] },
  ] }] }
  assert.equal(search(doc, 'POST /payments').filter(r => r.name === 'POST /payments').length, 1)
  const { selection } = search(doc, '/events')[0]
  assert.ok('messages' in selection)
  assert.equal(selection.workflow, 'check')
  assert.equal(selection.step, 3)
  assert.equal(selection.messages[0].branch, 'Retry? no')
  assert.equal(selection.messages[0].condition, 'Subscribed')
})

test('change markers survive grouped calls, nested views and operation references', () => {
  const doc: Diagram = JSON.parse(readFileSync(new URL('./changes.json', fixture), 'utf8'))
  const { graph, operations } = overview(doc)
  assert.equal(graph.edges[0].evidence[0].label, '= − 2 operations')
  assert.deepEqual(operations[0].map(m => m.change), ['unchanged', 'deleted'])
  assert.deepEqual(overview(doc.nodes[1].internals!).graph.nodes.map(n => n.change), ['update', 'create', 'delete'])
  const [flow] = resolve(doc)
  assert.equal(flow.change, 'modified')
  assert.deepEqual(flow.steps.map(s => 'decision' in s ? undefined : s.change), ['unchanged', 'created', 'created', 'unchanged'])
})
