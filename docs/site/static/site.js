const $ = selector => document.querySelector(selector)
const all = selector => [...document.querySelectorAll(selector)]
const theme = $('#theme')
const toggle = $('#toggle')
const versions = $('.versions')

theme.onclick = () => {
  const root = document.documentElement
  root.dataset.theme = root.dataset.theme === 'dark' ? 'light' : 'dark'
  try { localStorage.setItem('homonto-theme', root.dataset.theme) } catch {}
}
function setNav(open) {
  document.body.classList.toggle('nav-open', open)
  toggle.setAttribute('aria-expanded', open)
}
toggle.onclick = () => setNav(!document.body.classList.contains('nav-open'))
$('.shade').onclick = () => setNav(false)
document.addEventListener('click', event => {
  if (!versions.contains(event.target)) versions.open = false
  if (event.target.closest('.local-nav a')) $('.local-nav').open = false
})
const active = $('nav a[aria-current]')
if (active && active.offsetTop > $('#sidebar').clientHeight - 80) {
  $('#sidebar').scrollTop = active.offsetTop - 140
}
for (const button of all('.choices button')) {
  button.onclick = () => {
    for (const other of all('.choices button')) {
      other.setAttribute('aria-pressed', other === button)
      document.getElementById(other.getAttribute('aria-controls')).hidden = other !== button
    }
  }
}
for (const snippet of all('.snippet')) {
  const button = document.createElement('button')
  button.className = 'copy'
  button.title = 'Copy to clipboard'
  button.setAttribute('aria-label', button.title)
  button.append($('#copy').content.cloneNode(true))
  button.onclick = async () => {
    const code = snippet.querySelector('code')
    try {
      await navigator.clipboard.writeText(code.textContent.trimEnd())
      button.classList.add('done')
      button.setAttribute('aria-label', 'Copied')
      setTimeout(() => {
        button.classList.remove('done')
        button.setAttribute('aria-label', button.title)
      }, 1800)
    } catch {
      window.getSelection().selectAllChildren(code)
      button.title = 'Text selected. Copy with Ctrl+C or ⌘C.'
    }
  }
  snippet.querySelector('.code-head').append(button)
}

const terms = text => text.toLowerCase().trim().split(/\s+/).filter(Boolean)
const filter = $('.filter')
if (filter) {
  $('article h1').after(filter, $('#count'))
  const groups = all('article h2')
  const definitions = all('article h3')
  const input = filter.querySelector('input')
  input.oninput = () => {
    const words = terms(input.value)
    let count = 0
    for (const group of groups) group.hidden = true
    let group
    for (const heading of definitions) {
      if (heading.previousElementSibling.matches('h2')) group = heading.previousElementSibling
      const description = heading.nextElementSibling
      const entry = `${heading.textContent} ${description.textContent}`.toLowerCase()
      const match = words.every(word => entry.includes(word))
      heading.hidden = description.hidden = !match
      if (match) {
        group.hidden = false
        count++
      }
    }
    $('#count').textContent = count ? `${count} of ${definitions.length} terms` : 'No matches. Try another term.'
  }
  window.addEventListener('hashchange', () => {
    input.value = ''
    input.oninput()
    document.getElementById(location.hash.slice(1))?.scrollIntoView()
  })
}

const outline = all('aside a')
const sections = outline.map(a => document.getElementById(decodeURIComponent(a.hash.slice(1))))
let previous
function markSection() {
  const index = sections.findLastIndex(section => section && !section.hidden && section.getBoundingClientRect().top <= 130)
  const current = outline[index]
  if (current === previous) return
  previous?.classList.remove('active')
  current?.classList.add('active')
  previous = current
}
if (outline.length) {
  markSection()
  window.addEventListener('scroll', markSection, {passive: true})
}

const dialog = $('dialog')
const input = $('dialog input')
const results = $('#results')
let index
let selection = 0
function message(text) {
  const p = document.createElement('p')
  p.textContent = text
  results.replaceChildren(p)
}
function select(i) {
  const items = all('#results a')
  if (!items.length) return
  selection = (i + items.length) % items.length
  items.forEach((a, n) => a.classList.toggle('selected', n === selection))
  items[selection].scrollIntoView({block:'nearest'})
}
function search() {
  if (!index) return
  const words = terms(input.value)
  if (!words.length) return message('Search commands, settings and terms. Try “to promote” or “drift”.')
  const matches = []
  for (const item of index) {
    const heading = item.heading.toLowerCase()
    const text = item.text.toLowerCase()
    const score = words.map(word => heading === word ? 20 : heading.includes(word) ? 7 : text.includes(word) ? 1 : 0)
    if (score.every(Boolean)) matches.push({item, score:score.reduce((a,b) => a+b)})
  }
  if (!matches.length) return message('No matching sections in this version. Try fewer words.')
  results.replaceChildren()
  for (const {item} of matches.sort((a,b) => b.score - a.score).slice(0, 15)) {
    const link = document.createElement('a')
    link.href = item.href
    link.onclick = () => dialog.close()
    const start = Math.max(0, item.text.toLowerCase().indexOf(words[0]) - 40)
    for (const [tag, label] of [['small',item.page], ['strong',item.heading],
      ['span',(start ? '…' : '') + item.text.slice(start, start + 140)]]) {
      const el = document.createElement(tag)
      el.textContent = label
      link.append(el)
    }
    results.append(link)
  }
  select(0)
}
async function openSearch() {
  setNav(false)
  versions.open = false
  dialog.showModal()
  input.select()
  if (!index) {
    message('Loading search…')
    try {
      const response = await fetch('search.json')
      if (!response.ok) throw Error()
      index = await response.json()
    } catch {
      return message('Could not load search. Check your connection and reopen search to retry.')
    }
  }
  search()
}
$('#open-search').onclick = openSearch
if (/Mac|iPhone|iPad/.test(navigator.platform)) $('kbd').textContent = '⌘ K'
input.oninput = search
dialog.onclick = e => { if (e.target === dialog) dialog.close() }
document.addEventListener('keydown', e => {
  if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') {
    e.preventDefault()
    if (dialog.open) dialog.close()
    else openSearch()
  }
  if (e.key === 'Escape') {
    if (dialog.open) {
      e.preventDefault()
      dialog.close()
    }
    setNav(false)
    versions.open = false
  }
  if (e.target !== input) return
  if (['ArrowDown', 'ArrowUp', 'Enter'].includes(e.key)) e.preventDefault()
  if (e.key === 'ArrowDown') select(selection + 1)
  if (e.key === 'ArrowUp') select(selection - 1)
  if (e.key === 'Enter') $('#results .selected')?.click()
})
