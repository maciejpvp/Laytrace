import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import { participants, type Workflow } from '../src/features/architecture/model.ts'

const fixture = new URL('../../../../docs/examples/architecture.example.json', import.meta.url)
const { workflows }: { workflows: Workflow[] } = JSON.parse(readFileSync(fixture, 'utf8'))

test('participant order follows first contact across both branches and replies', () => {
  assert.deepEqual(participants(workflows[0]), ['browser', 's3', 'ingest', 'vision', 'model', 'index'])
  assert.deepEqual(participants(workflows[1]), ['browser', 'api', 'search', 'model', 'index'])
})
