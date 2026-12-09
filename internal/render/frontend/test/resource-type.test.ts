import assert from 'node:assert/strict'
import { test } from 'node:test'
import { changeRuleBorder, filterResourceChanges, shortResourceType } from '../src/lib/graph-view.ts'
import type { Resource } from '../src/lib/graph.types.ts'

test('combines rule matches without duplicates and excludes unavailable results from active filters', () => {
  const resources: Resource[] = [
    { id: 'both', name: 'Both rules', type: 'bucket', change: 'update', changeRuleMatches: ['a', 'b'] },
    { id: 'second', name: 'Second rule', type: 'bucket', change: 'create', changeRuleMatches: ['b'], changeRuleUnavailable: ['a'] },
    { id: 'unknown', name: 'Unknown', type: 'bucket', change: 'update', changeRuleUnavailable: ['a'] },
    { id: 'plain', name: 'No match', type: 'bucket', change: 'delete' },
    { id: 'unchanged', name: 'Unchanged', type: 'bucket', change: 'unchanged' },
  ]
  const ids = (rules: string[]) => filterResourceChanges(resources, new Set(rules)).map(({ id }) => id)
  assert.deepEqual(ids([]), ['both', 'second', 'unknown', 'plain'])
  assert.deepEqual(ids(['a']), ['both'])
  assert.deepEqual(ids(['a', 'b']), ['both', 'second'])
  assert.deepEqual(ids(['missing']), [])
})

test('the first matched rule with a color overrides the card border', () => {
  const rules = new Map([
    ['plain', { id: 'plain', path: ['memory_size'], message: 'Memory changed' }],
    ['first', { id: 'first', path: ['memory_size'], message: 'Memory changed', color: '#AABBCC' }],
    ['second', { id: 'second', path: ['memory_size'], message: 'Memory changed', color: '#123456' }],
  ])
  assert.equal(changeRuleBorder(['plain', 'first', 'second'], rules), '#AABBCC')
  assert.equal(changeRuleBorder(['second', 'first'], rules), '#123456')
  assert.equal(changeRuleBorder(['plain'], rules), undefined)
  assert.equal(changeRuleBorder(undefined, rules), undefined)
})

test('formats resource types for the changes explorer without changing the source identifier', () => {
  const examples = [
    { type: 'aws:apigatewayv2/api:Api', label: 'API' },
    { type: 'aws:apigatewayv2/route:Route', label: 'Route' },
    { type: 'aws:apigatewayv2/integration:Integration', label: 'Integration' },
    { type: 'aws:dynamodb/table:Table', label: 'Table' },
    { type: 'aws:ecs/service:Service', label: 'Service' },
    { type: 'AWS::S3::Bucket', label: 'Bucket' },
    { type: 'azure-native:storage:StorageAccount', label: 'Storage Account' },
    { type: 'aws_lambda_event_source_mapping', provider: 'aws', service: 'lambda', label: 'Event Source Mapping' },
    { type: 'kubernetes_deployment_v1', provider: 'kubernetes', label: 'Deployment V1' },
  ]
  for (const { label, ...resource } of examples) {
    const original = { ...resource }
    assert.equal(shortResourceType(resource), label, resource.type)
    assert.deepEqual(resource, original)
  }
})
