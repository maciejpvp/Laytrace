import { symbols } from '../src/features/architecture/icons.ts'
import { appendFile, readFile, readdir, writeFile } from 'node:fs/promises'
import { build } from 'vite'
import { viteConfig } from '../vite.config.ts'

await build({ ...viteConfig, configFile: false })

// Vite collects licenses for the main bundle. ELK is bundled only in the worker.
const elkPackage = import.meta.resolve('elkjs/package.json')
const { name, version, license } = JSON.parse(await readFile(new URL(elkPackage), 'utf8'))
const notice = await readFile(new URL('LICENSE.md', elkPackage), 'utf8')
await appendFile('dist/licenses.md', `\n## ${name} - ${version} (${license})\n\n${notice.trim()}\n`)

const icons = [
  ...Object.keys(symbols).map(name => 'lucide:' + name),
  ...(await readdir('../icons')).filter(file => file.endsWith('.svg')).map(file => 'aws:' + file.slice(0, -4)),
]
await writeFile('dist/icons.json', JSON.stringify(icons.sort(), null, 2) + '\n')
