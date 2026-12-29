// Run against the HTML from docs/examples/architecture.example.json.
import assert from 'node:assert/strict'
import { pathToFileURL } from 'node:url'

const { chromium } = await import(process.env.LAYTRACE_PLAYWRIGHT ?? 'playwright-core')
const url = pathToFileURL(process.argv[2]).href
const browser = await chromium.launch({ executablePath: process.argv[3], chromiumSandbox: true })
try {
  const page = await browser.newPage({ viewport: { width: 1440, height: 900 }, offline: true })
  const errors = []
  page.on('pageerror', error => errors.push(error.message))
  page.on('request', request => {
    if (/^https?:/.test(request.url())) errors.push(request.url())
  })
  const ready = layout => page.waitForSelector(`article[data-ready] [data-layout="${layout}"]`)
  async function overview() {
    await page.goto(url)
    await ready('overview')
    assert.equal(await page.locator('[data-component]').count(), 8)
    assert.equal(await page.locator('.arch-label').count(), 9)
    const boxes = await page.locator('.arch-card, .arch-label').evaluateAll(elements =>
      elements.map(element => element.getBoundingClientRect().toJSON()))
    for (const [i, a] of boxes.entries()) {
      assert.ok(a.left >= 0 && a.right <= 1440 && a.top >= 0 && a.bottom <= 900)
      for (const b of boxes.slice(i + 1)) {
        assert.ok(a.right <= b.left || b.right <= a.left || a.bottom <= b.top || b.bottom <= a.top)
      }
    }
    return boxes
  }
  const first = await overview()
  await page.reload()
  assert.deepEqual(await overview(), first)
  await page.locator('[data-component=ingest]').press('Enter')
  assert.match(await page.getByRole('dialog').innerText(), /Moderate images/)
  await page.keyboard.press('Escape')
  await page.getByRole('button', { name: 'Toggle theme' }).click()
  assert.equal(await page.locator('html').evaluate(el => getComputedStyle(el).colorScheme), 'light')
  await page.getByRole('combobox').selectOption('image-processing')
  await page.waitForURL(url + '#workflow=image-processing')
  await page.reload()
  await ready('sequence')
  assert.equal(await page.locator('.arch-message').count(), 10)
  assert.deepEqual(await page.locator('.arch-message b').allTextContents(), Array.from({ length: 10 }, (_, i) => String(i + 1)))
  assert.equal(await page.locator('[data-branch=yes] .arch-message').count(), 1)
  assert.match(await page.locator('[data-branch=yes]').innerText(), /Delete image/)
  assert.match(await page.locator('[data-branch=no]').innerText(), /Index metadata and vector/)
  await page.getByRole('combobox').selectOption('')
  await ready('overview')
  assert.equal(await page.locator('[data-component]').count(), 8)
  await page.goBack()
  await ready('sequence')
  assert.equal(await page.getByRole('combobox').inputValue(), 'image-processing')
  await page.goto(url + '?export=dark#workflow=search')
  await ready('sequence')
  assert.equal(await page.locator('html').evaluate(el => getComputedStyle(el).colorScheme), 'dark')
  assert.equal(await page.locator('nav, dialog').count(), 0)
  assert.equal(await page.locator('.arch-message').count(), 8)
  assert.deepEqual(errors, [])
  console.log('Offline overview, stable positions, controls, branch isolation and export passed')
} finally {
  await browser.close()
}
