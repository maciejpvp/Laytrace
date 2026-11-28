import { appendFile, readFile } from 'node:fs/promises'
import { build } from 'vite'
import { viteConfig } from '../vite.config.ts'

await build({ ...viteConfig, configFile: false })

// Vite collects licenses for the main bundle. ELK is bundled only in the worker.
const elkPackage = import.meta.resolve('elkjs/package.json')
const { name, version, license } = JSON.parse(await readFile(new URL(elkPackage), 'utf8'))
const notice = await readFile(new URL('LICENSE.md', elkPackage), 'utf8')
await appendFile('dist/licenses.md', `\n## ${name} - ${version} (${license})\n\n${notice.trim()}\n`)
