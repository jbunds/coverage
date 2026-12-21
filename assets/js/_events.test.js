import { describe, it, expect, vi, beforeEach } from 'bun:test'
// TODO(jbunds): replace `?n=${n++}` cache-busting with vi.resetModules() once Bun 1.5 stable ships;
//
//               once Bun 1.5 is adopted, the code that performs the dance to de-duplicate the
//               multiple `message` listeners that accumulate across tests can be removed

let n               = 0
let messageHandlers = []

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
    document.body.innerHTML = `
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

    postMessageSpy = vi.spyOn(document.getElementById('code').contentWindow, 'postMessage')

    localStorage.clear()
  })

  it('READY handler re-applies state on iframe navigation', async () => {
    await import(`./events.js?n=${n++}`)
    expect(document.documentElement.getAttribute('theme')).toBe('dark')
    document.getElementById('theme').click()
    window.dispatchEvent(new MessageEvent('message', { data: { type: 'READY' } }))
    expect(document.documentElement.getAttribute('theme')).toBe('light')
  })

  it('applies saved theme from localStorage', async () => {
    localStorage.setItem('theme', 'light')
    await import(`./events.js?n=${n++}`)
    expect(document.documentElement.getAttribute('theme')).toBe('light')
    expect(postMessageSpy).toHaveBeenCalledWith(
      { theme: 'light', type: 'TOGGLE_THEME' }, '*'
    )
  })

  it('theme button toggles dark <=> light', async () => {
    await import(`./events.js?n=${n++}`)
    expect(document.documentElement.getAttribute('theme')).toBe('dark')
    document.getElementById('theme').click()
    expect(document.documentElement.getAttribute('theme')).toBe('light')
    expect(localStorage.getItem('theme')).toBe('light')
  })

  it('tree-btn toggles hidden class on body', async () => {
    await import(`./events.js?n=${n++}`)
    expect(document.body.classList.contains('hidden')).toBe(false)
    document.getElementById('tree-btn').click()
    expect(document.body.classList.contains('hidden')).toBe(true)
  })

  it('expand button checks all tree checkboxes and updates label', async () => {
    await import(`./events.js?n=${n++}`)
    expect(document.getElementById('expand').textContent).toBe('expand')
    document.getElementById('expand').click()
    expect(document.getElementById('expand').textContent).toBe('collapse')
    expect([...document.querySelectorAll('.tree input[type="checkbox"]')].every(cb => cb.checked)).toBe(true)
  })

  it('lines button toggles attribute and posts', async () => {
    await import(`./events.js?n=${n++}`)
    document.getElementById('lines').click()
    expect(document.documentElement.getAttribute('line-numbers')).toBe('0')
    expect(postMessageSpy).toHaveBeenCalledWith(
      { lineNumbers: false, type: 'TOGGLE_LINE_NUMBERS' }, '*'
    )
  })

  it('funcs button posts TOGGLE_FUNCS to iframe', async () => {
    await import(`./events.js?n=${n++}`)
    document.getElementById('funcs').click()
    expect(postMessageSpy).toHaveBeenCalledWith(
      { type: 'TOGGLE_FUNCS' }, '*'
    )
  })
})

describe('events.js (multi-module: dropdown menu rendered)', () => {
  beforeEach(() => {
    document.body.innerHTML = `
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

    localStorage.clear()
  })

  it('loads without error when dropdown is present', async () => {
    await expect(import(`./events.js?n=${n++}`)).resolves.toBeDefined()
  })

  it('dropdown click checks target and ancestors, unchecks siblings', async () => {
    await import(`./events.js?n=${n++}`)
    document.querySelector('[data-for="mod-foo"]').click()
    expect(document.querySelector('#mod-foo > input').checked).toBe(true)   // target checked
    expect(document.querySelector('.tree > li > input').checked).toBe(true) // parent (ancestor) checked
    expect(document.querySelector('#mod-bar > input').checked).toBe(false)  // sibling unchecked
    expect(document.getElementById('modules-menu').checked).toBe(false)     // dropdown closed
  })

  it('mouseleave on dropdown-wrapper closes the menu', async () => {
    await import(`./events.js?n=${n++}`)
    document.getElementById('modules-menu').checked = true
    document.querySelector('.dropdown-wrapper').dispatchEvent(
      new MouseEvent('mouseleave')
    )
    expect(document.getElementById('modules-menu').checked).toBe(false)
  })

})
