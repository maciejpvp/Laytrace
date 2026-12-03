import assert from 'node:assert/strict'
import { test } from 'node:test'
import { edgeCover } from '../src/features/diagram/layout/edge-cover.ts'

test('only unrelated group backgrounds dim the wire', () => {
  const outer = { id: 'outer', parent: null }
  const inner = { id: 'inner', parent: outer }
  const child = { id: 'child', parent: inner }
  const sibling = { id: 'sibling', parent: inner }
  const outside = { id: 'outside', parent: null }
  const groups = [
    { id: 'outer', bounds: { x: 40, y: 0, width: 440, height: 300 } },
    { id: 'inner', bounds: { x: 280, y: 40, width: 180, height: 200 } },
    { id: 'foreign', bounds: { x: 120, y: 40, width: 100, height: 200 } },
    { id: 'missed', bounds: { x: 120, y: 245, width: 100, height: 40 } },
  ]
  const incoming = { d: '', points: [{ x: 0, y: 120 }, { x: 360, y: 120 }] }
  const internal = { d: '', points: [{ x: 330, y: 120 }, { x: 420, y: 120 }] }
  const through = { d: '', points: [{ x: 0, y: 120 }, { x: 520, y: 120 }] }
  const coveredBy = (cover: ReturnType<typeof edgeCover>) => cover?.groups.map(({ id }) => id)

  assert.deepEqual(coveredBy(edgeCover(incoming, outside, child, groups)), ['foreign'])
  assert.deepEqual(coveredBy(edgeCover(incoming, child, outside, groups)), ['foreign'])
  assert.deepEqual(coveredBy(edgeCover(incoming, outside, inner, groups)), ['foreign'])
  assert.equal(edgeCover(internal, child, sibling, groups), undefined)
  assert.deepEqual(coveredBy(edgeCover(through, outside, { id: 'other', parent: null }, groups)),
    ['outer', 'inner', 'foreign'])
})
