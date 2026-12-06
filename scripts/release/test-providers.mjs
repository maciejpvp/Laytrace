import assert from 'node:assert/strict';
import { execFile } from 'node:child_process';
import { mkdir, readFile, readdir, unlink, writeFile } from 'node:fs/promises';
import { createServer } from 'node:http';
import path from 'node:path';
import { pathToFileURL } from 'node:url';
import { promisify } from 'node:util';

const exec = promisify(execFile);
const cloudFormation = 'https://cloudformation.amazonaws.com/doc/2010-05-15/';
const sts = 'https://sts.amazonaws.com/doc/2011-06-15/';
const account = '123456789012';
const queue = name => ({ Type: 'AWS::SQS::Queue', Properties: { QueueName: name } });

async function testProviders(binary, workspace) {
  await mkdir(workspace, { recursive: true });
  assert.deepEqual(await readdir(workspace), [], 'Use a fresh provider test workspace');
  const cdk = path.join(workspace, 'cdk app');
  const base = path.join(workspace, 'pulumi-base');
  const consumer = path.join(workspace, 'pulumi-consumer');
  const terraform = path.join(workspace, 'terraform');
  const backend = path.join(workspace, 'backend');
  const pulumiHome = path.join(workspace, 'pulumi-home');
  const awsConfig = path.join(workspace, 'empty-aws-config');
  await Promise.all([cdk, base, consumer, terraform, backend, pulumiHome].map(dir => mkdir(dir, { recursive: true })));
  const template = { Resources: {
    Queue: queue('new-queue'),
    Topic: { Type: 'AWS::SNS::Topic', DependsOn: 'Queue' },
  } };
  const manifest = { version: '36.0.0', artifacts: { Main: {
    type: 'aws:cloudformation:stack', environment: `aws://${account}/us-east-1`,
    properties: { stackName: 'Main', templateFile: 'Main.template.json' },
  } } };
  await Promise.all([
    writeFile(awsConfig, ''),
    writeFile(path.join(cdk, 'cdk.json'), '{"app":"node app.cjs"}'),
    writeFile(path.join(cdk, 'app.cjs'), `
const fs = require('node:fs');
const path = require('node:path');
const out = process.env.CDK_OUTDIR;
fs.mkdirSync(out, { recursive: true });
fs.writeFileSync(path.join(out, 'manifest.json'), ${JSON.stringify(JSON.stringify(manifest))});
fs.writeFileSync(path.join(out, 'Main.template.json'), ${JSON.stringify(JSON.stringify(template))});
`),
    writeFile(path.join(base, 'Pulumi.yaml'), 'name: base\nruntime: yaml\noutputs:\n  fixture: from-base\n'),
    writeFile(path.join(consumer, 'Pulumi.yaml'), `name: consumer
runtime: yaml
resources:
  base:
    type: pulumi:pulumi:StackReference
    properties:
      name: organization/base/dev
outputs:
  fixture: \${base.outputs.fixture}
`),
    writeFile(path.join(terraform, 'main.tf'), `resource "terraform_data" "input" {
  input = "release"
}
resource "terraform_data" "downstream" {
  input = terraform_data.input.output
}
`),
  ]);
  const responses = {
    GetCallerIdentity: `<Account>${account}</Account><Arn>arn:aws:iam::${account}:user/fixture</Arn><UserId>fixture</UserId>`,
    DescribeStacks: `<Stacks><member><StackName>Main</StackName><StackStatus>CREATE_COMPLETE</StackStatus><StackId>arn:aws:cloudformation:us-east-1:${account}:stack/Main/fixture</StackId><CreationTime>2025-01-01T00:00:00Z</CreationTime></member></Stacks>`,
    GetTemplate: `<TemplateBody>${JSON.stringify({ Resources: { Queue: queue('old-queue') } })}</TemplateBody>`,
  };
  const aws = createServer(async (request, response) => {
    request.setEncoding('utf8');
    let body = '';
    for await (const chunk of request) body += chunk;
    const action = new URLSearchParams(body).get('Action');
    response.setHeader('content-type', 'text/xml');
    if (!Object.hasOwn(responses, action)) {
      response.statusCode = 400;
      response.end('<ErrorResponse><Error><Code>ValidationError</Code><Message>Unsupported fixture action</Message></Error></ErrorResponse>');
      return;
    }
    const namespace = action === 'GetCallerIdentity' ? sts : cloudFormation;
    response.end(`<${action}Response xmlns="${namespace}"><${action}Result>${responses[action]}</${action}Result><ResponseMetadata><RequestId>fixture</RequestId></ResponseMetadata></${action}Response>`);
  });
  await new Promise((resolve, reject) => aws.once('error', reject).listen(0, '127.0.0.1', resolve));
  const endpoint = `http://127.0.0.1:${aws.address().port}`;
  const env = {
    PATH: process.env.PATH, HOME: workspace, TMPDIR: workspace,
    AWS_ACCESS_KEY_ID: 'fixture', AWS_SECRET_ACCESS_KEY: 'fixture', AWS_DEFAULT_REGION: 'us-east-1', AWS_REGION: 'us-east-1',
    AWS_SHARED_CREDENTIALS_FILE: awsConfig, AWS_CONFIG_FILE: awsConfig, AWS_EC2_METADATA_DISABLED: 'true',
    AWS_ENDPOINT_URL: endpoint, AWS_ENDPOINT_URL_STS: endpoint, AWS_ENDPOINT_URL_CLOUDFORMATION: endpoint,
    CI: 'true', CDK_DISABLE_VERSION_CHECK: '1', CHECKPOINT_DISABLE: '1', TF_IN_AUTOMATION: '1',
    PULUMI_HOME: pulumiHome, PULUMI_BACKEND_URL: pathToFileURL(backend).href,
    PULUMI_CONFIG_PASSPHRASE: 'fixture', PULUMI_SKIP_UPDATE_CHECK: 'true',
  };
  const run = (command, args, cwd = workspace) => exec(command, args, { cwd, env, timeout: 60_000 });
  const previewArgs = (name, args) => ['preview', '--no-open', '--output', `${name}.html`, '--graph-output', `${name}.json`, ...args];
  const report = async (name, args) => {
    await run(binary, previewArgs(name, args));
    const html = await readFile(path.join(workspace, `${name}.html`), 'utf8');
    const json = await readFile(path.join(workspace, `${name}.json`), 'utf8');
    const graph = JSON.parse(json);
    assert.equal(graph.previewProvider, name);
    assert.equal(graph.schemaVersion, 1);
    assert.deepEqual(JSON.parse(html.match(/<script [^>]*id="laytrace-data"[^>]*>(.*?)<\/script>/s)?.[1]), graph);
    return { html, json, graph };
  };
  const edge = (graph, from, to, state) => {
    assert.ok(from && to, 'expected both dependency endpoints');
    const relation = graph.edges.find(item => item.kind === 'depends_on' && item.from === from.id &&
      item.to === to.id && item.state === state);
    assert.ok(relation, `missing ${state ?? 'target'} dependency from ${from.name} to ${to.name}`);
    return relation;
  };
  const checkPulumi = (graph) => {
    const source = graph.nodes.find(node => node.type === 'pulumi:pulumi:StackReference' && node.stack.endsWith('consumer/dev'));
    const target = graph.nodes.find(node => node.type === 'pulumi:pulumi:Stack' && node.stack.endsWith('base/dev'));
    assert.ok(edge(graph, source, target, 'after').evidence.some(item => item.source === 'stackReference'));
  };
  const checkCDK = (graph, state) => {
    const queueNode = graph.nodes.find(node => node.type === 'AWS::SQS::Queue' && node.name === 'Queue');
    const topic = graph.nodes.find(node => node.type === 'AWS::SNS::Topic' && node.name === 'Topic');
    assert.equal(queueNode?.change, 'replace');
    assert.equal(topic?.change, 'create');
    edge(graph, topic, queueNode, state);
  };
  const checkTerraform = (graph) => {
    const input = graph.nodes.find(node => node.type === 'terraform_data' && node.name === 'input');
    const downstream = graph.nodes.find(node => node.type === 'terraform_data' && node.name === 'downstream');
    assert.equal(downstream?.change, 'create');
    edge(graph, downstream, input, 'after');
  };
  try {
    await run('terraform', ['init', '-input=false', '-no-color'], terraform);
    await run('pulumi', ['stack', 'init', 'organization/base/dev', '--non-interactive'], base);
    await run('pulumi', ['stack', 'init', 'organization/consumer/dev', '--non-interactive'], consumer);
    // Store a plain output in the temporary local backend for the StackReference.
    await run('pulumi', ['up', '--stack=organization/base/dev', '--yes', '--skip-preview', '--non-interactive'], base);

    const pulumiArgs = ['--project', 'organization/base/dev=pulumi-base', '--project', 'organization/consumer/dev=pulumi-consumer'];
    const cdkArgs = ['--target', 'aws-cdk=cdk app'];
    const terraformArgs = ['--target', 'terraform=terraform'];
    checkPulumi((await report('pulumi', pulumiArgs)).graph);
    checkCDK((await report('aws-cdk', cdkArgs)).graph);
    checkTerraform((await report('terraform', terraformArgs)).graph);

    const args = [...pulumiArgs, ...cdkArgs, ...terraformArgs];
    const mixed = await report('mixed', args);
    checkPulumi(mixed.graph);
    checkCDK(mixed.graph, 'after');
    checkTerraform(mixed.graph);
    assert.equal(new Set(mixed.graph.nodes.map(node => node.id)).size, mixed.graph.nodes.length);

    const invalid = path.join(terraform, 'invalid.tf');
    await writeFile(invalid, 'invalid syntax {');
    try {
      await assert.rejects(run(binary, previewArgs('mixed', args)), error =>
        error.code === 1 && /terraform \(terraform\): Terraform plan failed/.test(error.stderr));
      assert.equal(await readFile(path.join(workspace, 'mixed.html'), 'utf8'), mixed.html);
      assert.equal(await readFile(path.join(workspace, 'mixed.json'), 'utf8'), mixed.json);
    } finally {
      await unlink(invalid);
    }
    console.log('Pulumi, AWS CDK, Terraform, mixed preview and failure preservation passed.');
  } finally {
    await new Promise(resolve => aws.close(resolve));
  }
}

assert.equal(process.argv.length, 4, 'usage: node test-providers.mjs LAYTRACE WORKSPACE');
await testProviders(path.resolve(process.argv[2]), path.resolve(process.argv[3]));
