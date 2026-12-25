import {readFileSync} from 'node:fs'
import MarkdownIt from 'markdown-it'

const esc = new MarkdownIt().utils.escapeHtml
export const repo = 'https://github.com/Novirmor/homonto'
export const url = page => page === 'README' ? 'index.html' : `${page}.html`
export const nav = [
  {name: 'Start here', items: [
    ['README', 'Overview', 'compass'], ['installation', 'Installation', 'download'],
    ['getting-started', 'First command', 'square-terminal'], ['compare-engines', 'Compare engines', 'git-branch'],
    ['glossary', 'Glossary', 'book-a'], ['troubleshooting', 'Troubleshooting', 'life-buoy'],
  ]},
  {name: 'Coding assistants', items: [
    ['opencode', 'OpenCode'], ['claude-code', 'Claude Code'], ['antigravity', 'Antigravity'],
  ]},
  {name: 'Workflows', items: [
    ['workflows', 'Choosing a workflow'], ['to-workflow', 'to', null, 'Resumable tasks'],
    ['onto-workflow', 'onto', null, 'Verified changes'], ['no-workflow', 'no', null, 'Direct edits'],
    ['h-workflow', 'h', null, 'Tickets and PRs'], ['experts', 'Domain experts'],
    ['workspaces', 'Workspaces'], ['workflow-cleanup', 'Cleanup'],
  ]},
  {name: 'Configuration', items: [
    ['examples', 'Examples'], ['configuration', 'homonto.toml'], ['catalog', 'Catalog'],
    ['subagents', 'Agents and permissions'], ['project-context', 'Project context'],
    ['secrets', 'Secrets'], ['remote-sources', 'Remote sources'],
  ]},
  {name: 'CLI reference', items: [
    ['cli-reference', 'homonto'], ['to-reference', 'to'], ['onto-reference', 'onto'],
  ]},
  {name: 'How it works', items: [
    ['concepts', 'Concepts'], ['projection-and-state', 'Projection and state'], ['principles', 'Principles'],
  ]},
]

function icon(name) {
  return readFileSync(`node_modules/lucide-static/icons/${name}.svg`, 'utf8')
    .replace('<svg', '<svg aria-hidden="true"')
}

const flows = [
  ['to', 'Resumable tasks', 'Add a --json flag to the list command. Keep the default output unchanged.',
    'Keep a plan and verification results in docs/tasks/ so you can pick up the work in another session.'],
  ['onto', 'Verified changes', 'Switch to cursor pagination. Verify that no notes are skipped between pages.',
    'Review a proposal and design, verify individual scenarios and record how the change was integrated.'],
  ['no', 'Direct edits', 'Fix the typo in the CLI help text and review the diff.',
    'Make a focused change with an implementer and reviewer, without creating a task directory.'],
  ['h', 'Tickets and PRs', 'How should search work when a note contains more than one language?',
    'Explore a decision before coding. Use the h commands to turn a design into tickets or review a GitHub pull request.'],
]

function overview(assets) {
  return `<section class="intro">
    <div><h1>homonto docs</h1>
    <p>Set up coding agents, choose a workflow and track changes across OpenCode, Claude Code and Antigravity.</p>
    <div class="actions"><a class="primary" href="getting-started.html">Get started ${icon('arrow-right')}</a>
    <a href="installation.html">${icon('download')} Install CLI</a></div></div>
    <img src="${assets}stack.svg" alt="" width="420" height="300"></section>
    <section class="picker"><h2>Choose a workflow</h2>
    <div class="flows"><div class="choices" aria-label="Workflow examples" role="group">
      ${flows.map(([key, name], i) => `<button aria-pressed="${!i}" aria-controls="flow-${key}"><code>/${key === 'h' ? 'h-*' : key}</code>${name}${icon('chevron-right')}</button>`).join('')}
    </div><div class="preview">
    ${flows.map(([key, , prompt, desc], i) => `<section id="flow-${key}" ${i ? 'hidden' : ''}>
     <div class="snippet"><div class="code-head">${icon('square-terminal')} Assistant prompt</div>
     <pre><code><b>/${key === 'h' ? 'h-grill' : key}</b> ${esc(prompt)}</code></pre></div>
     <p>${desc}</p><a href="${key}-workflow.html">Read the ${key} guide ${icon('arrow-right')}</a></section>`).join('')}
    </div></div></section>`
}

export function layout(doc, edition, editions) {
  const {page, title, body, toc, file} = doc
  const {ref, pages, dir} = edition
  const home = page === 'README'
  const root = dir ? '../' : './'
  const assets = root + 'assets/'
  const groups = nav.map(g => ({...g, items:g.items.filter(([id]) => pages.includes(id))}))
  const entries = groups.flatMap(g => g.items)
  const current = entries.findIndex(([id]) => id === page)
  const group = groups.find(g => g.items.some(([id]) => id === page))
  const contents = toc.map(t => `<a href="#${esc(t.id)}">${esc(t.heading)}</a>`).join('')
  const versions = editions.map(ed => {
    const target = ed.pages.includes(page) ? url(page)
      : page === 'glossary' ? 'concepts.html#glossary' : 'index.html'
    return `<a href="${root}${ed.dir}${target}" ${ref === ed.ref ? 'aria-current="true"' : ''}>
    ${ed.ref}${!home && target === 'index.html' ? ' · Overview' : ''}${ref === ed.ref ? icon('check') : ''}</a>`
  }).join('')
  return `<!doctype html>
<html lang="en"><head><meta charset="UTF-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>${esc(title)} · homonto ${ref}</title>
<link rel="icon" href="${assets}mark.svg"><link rel="stylesheet" href="${assets}style.css">
<script>try {document.documentElement.dataset.theme = localStorage.getItem('homonto-theme') || 'light'} catch {}</script>
<script defer src="${assets}site.js"></script></head>
<body>
<a class="skip" href="#content">Skip to content</a>
<header><div class="bar">
  <button class="mobile" id="toggle" aria-expanded="false" aria-controls="sidebar" aria-label="Navigation">${icon('menu')}</button>
  <a class="brand" href="index.html"><img src="${assets}mark.svg" width="32" height="32" alt="">homonto</a>
  <details class="versions"><summary aria-label="Documentation version: ${ref}">${ref} ${icon('chevron-down')}</summary>
    <div><strong>Documentation version</strong>${versions}</div></details>
  <button id="open-search" aria-label="Search documentation">${icon('search')}<span>Search docs</span><kbd>Ctrl K</kbd></button>
  <a class="github" href="${repo}">GitHub ${icon('arrow-up-right')}</a>
  <button id="theme" aria-label="Toggle dark mode">${icon('moon')}${icon('sun')}</button>
</div></header>
<div class="shell">
<nav id="sidebar" aria-label="Documentation">
${groups.map(g => `<section><strong>${g.name}</strong>${g.items.map(([id,label,symbol,hint]) =>
  `<a href="${url(id)}"${id === page ? ' aria-current="page"' : ''}>${symbol ? icon(symbol) : ''}${hint ? `<code>/${label === 'h' ? 'h-*' : label}</code>${hint}` : label}</a>`).join('')}</section>`).join('')}
<a class="mobile" href="${repo}">GitHub ${icon('arrow-up-right')}</a>
</nav>
<div class="shade"></div>
<main id="content" class="${home ? 'home' : 'reader'}">
  ${home ? overview(assets) : `<div class="crumb"><a href="index.html">Docs</a> ${icon('chevron-right')} ${group?.name ?? 'Guides'}</div>
    <details class="local-nav"><summary>On this page</summary>${contents}</details>`}
  <article ${home ? `id="homonto-documentation"` : ''}>
    ${page === 'glossary' ? `<label class="filter">${icon('search')}<input type="search" aria-label="Filter glossary" placeholder="Filter terms and definitions"></label><p role="status" id="count"></p>` : ''}
    ${home ? body.slice(body.indexOf('<h2 ')) : body}
  </article>
  <footer><a href="${repo}/blob/${ref}/${file}">${icon('file-text')} View Markdown</a>
  ${entries[current+1] ? `<a href="${url(entries[current+1][0])}">Next: ${entries[current+1][1]} ${icon('arrow-right')}</a>` : ''}</footer>
</main>
${home ? '' : `<aside><strong>On this page</strong>${contents}</aside>`}
</div>
<dialog aria-label="Search documentation"><form method="dialog">${icon('search')}<input type="search" placeholder="Search ${ref} docs" aria-label="Search ${ref} docs" autofocus autocomplete="off">
<button aria-label="Close search">Esc</button></form><div id="results"></div></dialog>
<template id="copy">${icon('copy')}${icon('check')}</template>
</body></html>`
}
