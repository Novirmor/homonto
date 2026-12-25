import {execFileSync} from 'node:child_process'
import {cpSync, mkdirSync, readdirSync, readFileSync, rmSync, writeFileSync} from 'node:fs'
import {posix} from 'node:path'
import {fileURLToPath} from 'node:url'
import MarkdownIt from 'markdown-it'
import GithubSlugger from 'github-slugger'
import hljs from 'highlight.js'
import {renderMermaidSVG} from 'beautiful-mermaid'
import {layout, nav, url, repo} from './layout.mjs'

process.chdir(fileURLToPath(new URL('.', import.meta.url)))
const git = (...args) => execFileSync('git', args, {encoding: 'utf8'}).trimEnd()
const tags = git('tag', '--sort=-version:refname', '--list', 'v*').split('\n')
  .filter(tag => /^v\d+\.\d+\.\d+$/.test(tag)).slice(0, 3)
const editions = ['main', ...tags].map(ref => {
  const files = ref === 'main' ? readdirSync('../guides')
    : git('ls-tree', '--full-tree', '--name-only', `${ref}:docs/guides`).split('\n')
  const pages = files.filter(f => f.endsWith('.md')).map(f => f.slice(0, -3))
  if (!pages.includes('README')) throw Error(`${ref} has no documentation index`)
  return {ref, pages, dir: ref === 'main' ? '' : `${ref}/`}
})

const md = new MarkdownIt({html: false})
const esc = md.utils.escapeHtml
md.renderer.rules.table_open = () => '<div class="table-wrap"><table>'
md.renderer.rules.table_close = () => '</table></div>'
md.renderer.rules.fence = (tokens, i) => {
  const {info, content} = tokens[i]
  const lang = info.trim().split(/\s+/)[0]
  if (lang === 'mermaid') {
    const diagram = renderMermaidSVG(content, {bg: '#fff', fg: '#16244a', accent: '#355be9'})
    return `<div class="diagram">${diagram}</div>`
  }
  const code = hljs.getLanguage(lang)
    ? hljs.highlight(content, {language: lang, ignoreIllegals: true}).value : esc(content)
  return `<div class="snippet"><div class="code-head">${esc(lang || 'text')}</div><pre><code>${code}</code></pre></div>`
}

function resolveLink(href, edition) {
  if (/^(#|https?:|mailto:)/.test(href)) return href
  const [file, hash] = href.split('#')
  const path = posix.join('docs/guides', file)
  const page = posix.basename(path, '.md')
  const target = posix.dirname(path) === 'docs/guides' && edition.pages.includes(page)
    ? url(page) : `${repo}/${path.endsWith('/') ? 'tree' : 'blob'}/${edition.ref}/${path}`
  return target + (hash ? `#${hash}` : '')
}

function render(page, edition, search) {
  const file = `docs/guides/${page}.md`
  const source = edition.ref === 'main' ? readFileSync(`../../${file}`, 'utf8')
    : git('show', `${edition.ref}:${file}`)
  const tokens = md.parse(source, {})
  const slugger = new GithubSlugger()
  const toc = []
  let title = page
  let section
  for (const [i, token] of tokens.entries()) {
    if (token.type === 'heading_open') {
      const heading = tokens[i + 1].children.map(t => t.content).join('')
      const id = slugger.slug(heading)
      token.attrSet('id', id)
      if (token.tag === 'h1') title = heading
      if (token.tag === 'h2') toc.push({heading, id})
      section = {page: title, heading, href: `${url(page)}#${id}`, text: ''}
      search.push(section)
    }
    if (token.type === 'inline') {
      for (const child of token.children) {
        if (child.type === 'link_open') child.attrSet('href', resolveLink(child.attrGet('href'), edition))
        if (section && tokens[i - 1]?.type !== 'heading_open') section.text += child.content || ' '
      }
      if (section) section.text += ' '
    }
    if (section && token.type === 'fence') section.text += token.content + ' '
  }
  const body = md.renderer.render(tokens, md.options, {})
  return {page, title, body, toc, file}
}

rmSync('dist', {recursive: true, force: true})
cpSync('static', 'dist/assets', {recursive: true})
for (const name of ['inter', 'space-grotesk', 'jetbrains-mono']) {
  const dir = `node_modules/@fontsource-variable/${name}`
  cpSync(`${dir}/files/${name}-latin-wght-normal.woff2`, `dist/assets/${name}.woff2`)
  cpSync(`${dir}/LICENSE`, `dist/assets/${name}-LICENSE.txt`)
}
cpSync('node_modules/lucide-static/LICENSE', 'dist/assets/lucide-LICENSE.txt')
writeFileSync('dist/.nojekyll', '')
for (const edition of editions) {
  const search = []
  const dest = `dist/${edition.dir}`
  mkdirSync(dest, {recursive: true})
  const links = nav.flatMap(group => group.items.map(([id]) => id))
  for (const page of edition.pages) {
    if (edition.ref === 'main' && !links.includes(page)) throw Error(`Missing navigation: ${page}`)
    const document = render(page, edition, search)
    writeFileSync(dest + url(page), layout(document, edition, editions))
  }
  for (const entry of search) entry.text = entry.text.replace(/\s+/g, ' ').trim()
  writeFileSync(dest + 'search.json', JSON.stringify(search))
  console.log(`${edition.ref}: ${edition.pages.length} guides, ${search.length} searchable sections`)
}
