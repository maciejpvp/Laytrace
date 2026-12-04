import assert from 'node:assert/strict'
import { test } from 'node:test'
import { shortResourceType } from '../src/lib/graph-view.ts'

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
