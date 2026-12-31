// this name of this file is prefixed with an underscore
// to exclude it from being embedded in the executable:
//
//   pkg.go.dev/embed#hdr-Directives
import { beforeEach, describe, expect, it, vi } from 'bun:test'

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
    parentPostMessage.mockClear()
    document.body.innerHTML = `
      <div class="func"><input type="checkbox" checked></div>
      <div class="func"><input type="checkbox"></div>
    `
    Object.defineProperty(window, 'parent', {
      value: {
        postMessage: parentPostMessage,
      }
    })
    document.documentElement.removeAttribute('theme')
    document.documentElement.removeAttribute('line-numbers')
    document.body.classList.remove('line-numbers')

    vi.resetModules()
  })

  it('sends READY to parent on load', async () => {
    await import(`./child.js`)
    expect(messageHandlers).toHaveLength(1)
    expect(parentPostMessage).toHaveBeenCalledTimes(1)
    expect(parentPostMessage).toHaveBeenCalledWith({ type: 'READY' }, '*')
  })

  it('handles TOGGLE_THEME message', async () => {
    await import(`./child.js`)
    window.dispatchEvent(new MessageEvent('message', {
      data: { theme: 'light', type: 'TOGGLE_THEME' },
      source: window.parent,
    }))
    expect(document.documentElement.getAttribute('theme')).toBe('light')
  })

  it('handles TOGGLE_LINE_NUMBERS message', async () => {
    await import(`./child.js`)
    window.dispatchEvent(new MessageEvent('message', {
      data: { lineNumbers: true, type: 'TOGGLE_LINE_NUMBERS' },
      source: window.parent,
    }))
    expect(document.body.classList.contains('line-numbers')).toBe(true)
  })

  it('TOGGLE_FUNCS checks all when any unchecked', async () => {
    await import(`./child.js`)
    window.dispatchEvent(new MessageEvent('message', {
      data: { type: 'TOGGLE_FUNCS' },
      source: window.parent,
    }))
    expect([...document.querySelectorAll('.func input')].every(b => b.checked)).toBe(true)
  })

  it('TOGGLE_FUNCS unchecks all when all are checked', async () => {
    await import(`./child.js`)
    document.querySelectorAll('.func input').forEach(b => { b.checked = true })

    window.dispatchEvent(new MessageEvent('message', {
      data: { type: 'TOGGLE_FUNCS' },
      source: window.parent,
    }))

    expect([...document.querySelectorAll('.func input')].every(b => !b.checked)).toBe(true)
  })

  it('ignores null event.data', async () => {
    await import(`./child.js`)
    document.querySelectorAll('.func input').forEach(b => { b.checked = false })

    window.dispatchEvent(new MessageEvent('message', {
      data: null,
      source: window.parent,
    }))

    expect([...document.querySelectorAll('.func input')].every(b => !b.checked)).toBe(true)
    expect(parentPostMessage).toHaveBeenCalledTimes(1)
  })
})
