import { execFileSync } from 'node:child_process'
import { copyFileSync, cpSync, mkdirSync, writeFileSync } from 'node:fs'
import { basename, join } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = fileURLToPath(new URL('../../', import.meta.url))
const publicDir = join(root, 'site/.cache/public')
const viewer = join(root, 'internal/render/frontend')
const assets = join(publicDir, 'assets')

mkdirSync(assets, { recursive: true })
cpSync(join(root, 'site/showcase'), join(publicDir, 'showcase'), { recursive: true })
cpSync(join(viewer, 'src/assets/brand'), join(assets, 'brand'), { recursive: true })

for (const file of ['AGENT_GUIDE.md', 'docs/images/demo-flow.png', 'docs/images/demo-flow-light.png', 'docs/images/vscode-demo.gif', 'site/sitemap.xml', 'site/google5b10bb6d768da377.html']) {
  copyFileSync(join(root, file), join(publicDir, basename(file)))
}
copyFileSync(join(viewer, 'dist/viewer.css'), join(assets, 'viewer.css'))
copyFileSync(join(viewer, 'dist/licenses.md'), join(assets, 'viewer-licenses.md'))

const skills = {
  'infra-report': [],
  'laytrace-diagram': ['references/schema.json', 'references/schema-v2.json', 'references/knowledge.md', 'agents/openai.yaml'],
  'cost-estimate': ['references/assumptions.md', 'references/context.md', 'scripts/context.py'],
}
const skillSources = join(root, 'skills')
const skillDownloads = join(publicDir, 'skills')
const markdown = ['SKILL.md', 'example-prompt.md']

for (const [name, support] of Object.entries(skills)) {
  const files = [...markdown, ...support].map(file => join(name, file))
  for (const file of files) {
    cpSync(join(skillSources, file), join(skillDownloads, file))
  }
  execFileSync('tar', [
    '-czf', join(skillDownloads, `${name}.tar.gz`), '-C', skillSources,
    ...files,
  ], { env: { ...process.env, COPYFILE_DISABLE: '1' } })
}

const demo = execFileSync('go', ['run', './site/render', 'site/demo.graph.json'], {
  cwd: root,
  maxBuffer: 16 * 1024 * 1024,
})
writeFileSync(join(publicDir, 'demo.html'), demo)

for (const name of ['payment-api', 'changes']) {
  const input = join(root, 'docs/examples', name + '.json')
  execFileSync('go', ['run', './cmd/laytrace', 'diagram', input, '-o', join(publicDir, name + '.html')], { cwd: root })
}

execFileSync('go', [
  'run', './cmd/laytrace', 'render', '--provider=terraform',
  '--input', 'testdata/terraform/shop.plan.json',
  '--input', 'testdata/terraform/shop.plan.dot',
  '--output', join(publicDir, 'terraform-review.html'),
], { cwd: root })
