// this name of this file is prefixed with an underscore
// to exclude it from being embedded in the executable:
//
//   pkg.go.dev/embed#hdr-Directives
import { beforeEach, describe, expect, it, vi } from 'bun:test'

let messageHandlers = []

const singleModuleHTML = `
  <iframe id="code"></iframe>
  <button id="theme"></button>
  <button id="tree-btn"></button>
  <button id="expand">expand</button>
  <button id="lines"></button>
  <button id="funcs"></button>
  <ul class="tree">
    <li><input type="checkbox"/></li>
    <li><input type="checkbox"/></li>
  </ul>
`

const origAddEventListener = window.addEventListener.bind(window)

window.addEventListener = (type, handler, ...rest) => {
  if (type === 'message') messageHandlers.push(handler)
  origAddEventListener(type, handler, ...rest)
}

describe('events.js (single-module: no dropdown menu)', () => {
  let postMessageSpy

  beforeEach(() => {
    for (const h of messageHandlers) window.removeEventListener('message', h)
    messageHandlers = []
    document.body.innerHTML = singleModuleHTML
    postMessageSpy = vi.spyOn(document.getElementById('code').contentWindow, 'postMessage')
    localStorage.clear()
    vi.resetModules()
  })

  it('READY handler re-applies state on iframe navigation', async () => {
    await import(`./events.js`)
    expect(document.documentElement.getAttribute('theme')).toBe('dark')
    document.getElementById('theme').click()
    window.dispatchEvent(new MessageEvent('message', { data: { type: 'READY' } }))
    expect(document.documentElement.getAttribute('theme')).toBe('light')
  })

  it('applies saved theme from localStorage', async () => {
    localStorage.setItem('theme', 'light')
    await import(`./events.js`)
    expect(document.documentElement.getAttribute('theme')).toBe('light')
    expect(postMessageSpy).toHaveBeenCalledWith(
      { theme: 'light', type: 'TOGGLE_THEME' }, '*'
    )
  })

  it('theme button toggles dark <=> light', async () => {
    await import(`./events.js`)
    expect(document.documentElement.getAttribute('theme')).toBe('dark')
    document.getElementById('theme').click()
    expect(document.documentElement.getAttribute('theme')).toBe('light')
    expect(localStorage.getItem('theme')).toBe('light')
  })

  it('tree-btn toggles hidden class on body', async () => {
    await import(`./events.js`)
    expect(document.body.classList.contains('hidden')).toBe(false)
    document.getElementById('tree-btn').click()
    expect(document.body.classList.contains('hidden')).toBe(true)
  })

  it('expand button checks all tree checkboxes and updates label', async () => {
    await import(`./events.js`)
    expect(document.getElementById('expand').textContent).toBe('expand')
    document.getElementById('expand').click()
    expect(document.getElementById('expand').textContent).toBe('collapse')
    expect([...document.querySelectorAll('.tree input[type="checkbox"]')].every(cb => cb.checked)).toBe(true)
  })

  it('lines button toggles attribute and posts', async () => {
    await import(`./events.js`)
    document.getElementById('lines').click()
    expect(document.documentElement.getAttribute('line-numbers')).toBe('0')
    expect(postMessageSpy).toHaveBeenCalledWith(
      { lineNumbers: false, type: 'TOGGLE_LINE_NUMBERS' }, '*'
    )
  })

  it('funcs button posts TOGGLE_FUNCS to iframe', async () => {
    await import(`./events.js`)
    document.getElementById('funcs').click()
    expect(postMessageSpy).toHaveBeenCalledWith(
      { type: 'TOGGLE_FUNCS' }, '*'
    )
  })

  it('.tree change syncs expand button text', async () => {
    await import(`./events.js`)
    const cbs = document.querySelectorAll('.tree input[type="checkbox"]')
    cbs[0].checked = true
    document.querySelector('.tree').dispatchEvent(new Event('change', { bubbles: true }))
    expect(document.getElementById('expand').textContent).toBe('collapse')

    cbs[0].checked = false
    document.querySelector('.tree').dispatchEvent(new Event('change', { bubbles: true }))
    expect(document.getElementById('expand').textContent).toBe('expand')
  })
})

const multiModuleHTML = `
  <iframe id="code"></iframe>
  <button id="theme"></button>
  <button id="tree-btn"></button>
  <button id="expand">expand</button>
  <button id="lines"></button>
  <button id="funcs"></button>
  <div class="dropdown-wrapper">
    <input type="checkbox" id="modules-menu"/>
    <div class="dropdown-menu">
      <span data-for="mod-foo" class="dropdown-link">foo</span>
      <span data-for="mod-bar" class="dropdown-link">bar</span>
    </div>
  </div>
  <ul class="tree">
    <li><input type="checkbox"/>
      <ul>
        <li id="mod-foo"><input type="checkbox"/></li>
        <li id="mod-bar"><input type="checkbox"/></li>
      </ul>
    </li>
  </ul>
`

describe('events.js (multi-module: dropdown menu rendered)', () => {
  beforeEach(() => {
    for (const h of messageHandlers) window.removeEventListener('message', h)
    messageHandlers = []
    document.body.innerHTML = multiModuleHTML
    localStorage.clear()
    vi.resetModules()
  })

  it('loads without error when dropdown is present', async () => {
    await expect(import(`./events.js`)).resolves.toBeDefined()
  })

  it('dropdown click checks target and ancestors, unchecks siblings', async () => {
    await import(`./events.js`)
    document.querySelector('[data-for="mod-foo"]').click()
    expect(document.querySelector('#mod-foo > input').checked).toBe(true)   // target checked
    expect(document.querySelector('.tree > li > input').checked).toBe(true) // parent (ancestor) checked
    expect(document.querySelector('#mod-bar > input').checked).toBe(false)  // sibling unchecked
    expect(document.getElementById('modules-menu').checked).toBe(false)     // dropdown closed
  })

  it('mouseleave on dropdown-wrapper closes the menu', async () => {
    await import(`./events.js`)
    document.getElementById('modules-menu').checked = true
    document.querySelector('.dropdown-wrapper').dispatchEvent(
      new MouseEvent('mouseleave')
    )
    expect(document.getElementById('modules-menu').checked).toBe(false)
  })

  it('Escape key closes the dropdown', async () => {
    await import(`./events.js`)
    document.getElementById('modules-menu').checked = true
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
    expect(document.getElementById('modules-menu').checked).toBe(false)
  })

  it('click outside dropdown-wrapper closes the menu', async () => {
    await import(`./events.js`)
    document.getElementById('modules-menu').checked = true
    document.body.dispatchEvent(new MouseEvent('click', { bubbles: true }))
    expect(document.getElementById('modules-menu').checked).toBe(false)
  })

  it('dropdown click on non-link element is a no-op', async () => {
    await import(`./events.js`)
    document.querySelector('.dropdown-menu').dispatchEvent(
      new MouseEvent('click', { bubbles: true })
    )
    const cbs = document.querySelectorAll('.tree input[type="checkbox"]')
    expect([...cbs].every(cb => !cb.checked)).toBe(true)
  })
})
