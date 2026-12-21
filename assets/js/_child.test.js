import { describe, it, expect, vi, beforeEach } from 'bun:test'
// TODO(jbunds): replace `?n=${n++}` cache-busting with vi.resetModules() once Bun 1.5 stable ships
//
//               once Bun 1.5 is adopted, the code that performs the dance to de-duplicate the
//               multiple `message` listeners that accumulate across tests can be removed


let n               = 0
let messageHandlers = []

const parentPostMessage    = vi.fn()
const origAddEventListener = window.addEventListener.bind(window)

window.addEventListener = (type, handler, ...rest) => {
  if (type === 'message') messageHandlers.push(handler)
  origAddEventListener(type, handler, ...rest)
}

describe('child.js', () => {
  beforeEach(() => {
    for (const h of messageHandlers) window.removeEventListener('message', h)
    messageHandlers = []
    document.body.innerHTML = `
      <div class="func"><input type="checkbox" checked></div>
      <div class="func"><input type="checkbox"></div>
    `
    const parentDoc = document.implementation.createHTMLDocument()
    parentDoc.documentElement.setAttribute('theme', 'dark')
    parentDoc.documentElement.setAttribute('line-numbers', '0')
    Object.defineProperty(window, 'parent', {
      value: {
        document:    parentDoc,
        postMessage: parentPostMessage,
      }
    })
    document.documentElement.removeAttribute('theme')
    document.documentElement.removeAttribute('line-numbers')
    document.body.classList.remove('line-numbers')
  })

  it('syncs theme from parent on load', async () => {
    await import(`./child.js?n=${n++}`)
    expect(parentPostMessage).toHaveBeenCalledWith({ type: 'READY' }, '*')
  })

  it('handles TOGGLE_THEME message', async () => {
    await import(`./child.js?n=${n++}`)
    window.dispatchEvent(new MessageEvent('message', {
      data: { theme: 'light', type: 'TOGGLE_THEME' },
      source: window.parent,
    }))
    expect(document.documentElement.getAttribute('theme')).toBe('light')
  })

  it('handles TOGGLE_LINE_NUMBERS message', async () => {
    await import(`./child.js?n=${n++}`)
    window.dispatchEvent(new MessageEvent('message', {
      data: { lineNumbers: true, type: 'TOGGLE_LINE_NUMBERS' },
      source: window.parent,
    }))
    expect(document.body.classList.contains('line-numbers')).toBe(true)
  })

  it('TOGGLE_FUNCS checks all when any unchecked', async () => {
    await import(`./child.js?n=${n++}`)
    window.dispatchEvent(new MessageEvent('message', {
      data: { type: 'TOGGLE_FUNCS' },
      source: window.parent,
    }))
    expect([...document.querySelectorAll('.func input')].every(b => b.checked)).toBe(true)
  })
})
