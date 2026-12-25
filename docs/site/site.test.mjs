import {test} from 'node:test'
import assert from 'node:assert/strict'
import {readdirSync, readFileSync} from 'node:fs'
import {posix} from 'node:path'

// Resolve relative paths as if the artifact were mounted at /homonto/.
const files = new Set(readdirSync('dist', {recursive:true}))
const pages = new Map()
for (const path of files) {
  if (!path.endsWith('.html')) continue
  const html = readFileSync(`dist/${path}`, 'utf8')
  const ids = new Set([...html.matchAll(/ id="([^"]+)"/g)].map(m => m[1]))
  pages.set(path, {html, ids})
}

function checkURL(source, link) {
  const target = new URL(link, `https://docs.invalid/homonto/${source}`)
  if (target.hostname !== 'docs.invalid') return
  const path = decodeURIComponent(target.pathname).slice('/homonto/'.length)
  assert.ok(files.has(path), `Missing file: ${source} → ${link}`)
  if (target.hash) {
    const id = decodeURIComponent(target.hash.slice(1))
    assert.ok(pages.get(path)?.ids.has(id), `Missing anchor: ${source} → ${link}`)
  }
}

test('links, navigation and assets work below a project subpath', () => {
  assert.ok(pages.has('index.html'))
  for (const [path, {html}] of pages) {
    for (const [, link] of html.matchAll(/ (?:href|src)="([^"]+)"/g)) checkURL(path, link)
  }
})

test('each version indexes its own pages and links to real sections', () => {
  for (const path of files) {
    if (posix.basename(path) !== 'search.json') continue
    const entries = JSON.parse(readFileSync(`dist/${path}`, 'utf8'))
    const indexed = new Set()
    for (const {href} of entries) {
      checkURL(path, href)
      const file = href.split('#')[0]
      assert.equal(posix.basename(file), file, 'search must stay within the current version')
      indexed.add(file)
    }
    const expected = [...pages.keys()].filter(p => posix.dirname(p) === posix.dirname(path))
    assert.deepEqual(indexed, new Set(expected.map(p => posix.basename(p))))
  }
  assert.ok(files.has('search.json'))
  assert.ok(pages.get('glossary.html').ids.has('drift'))
})
