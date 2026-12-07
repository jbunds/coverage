import { describe, it, expect, vi, beforeEach, afterEach } from 'bun:test'
// TODO(jbunds): replace `?n=${n++}` cache-busting with vi.resetModules() once Bun 1.5 stable ships

let n = 0

describe('events.js', () => {
  let postMessageSpy, originalMatchMedia

  beforeEach(() => {
    document.body.innerHTML = `
      <iframe id="code"></iframe>
      <button id="theme">theme</button>
      <button id="tree-btn">tree</button>
      <button id="expand">expand</button>
      <button id="lines">lines</button>
      <button id="funcs">funcs</button>
      <div class="tree"><input type="checkbox" id="modules-menu"><input type="checkbox"></div>
      <div class="dropdown-wrapper">
        <div class="dropdown-menu"><a class="dropdown-link" data-for="mod1"></a></div>
      </div>
      <ul><li id="mod1"><input type="checkbox"></li></ul>
    `

    postMessageSpy = vi.spyOn(document.getElementById('code').contentWindow, 'postMessage')

    originalMatchMedia    = globalThis.matchMedia
    globalThis.matchMedia = vi.fn().mockReturnValue({ matches: true })

    localStorage.clear()
  })

  afterEach(() => {
    globalThis.matchMedia = originalMatchMedia
  })

  it('applies saved theme from localStorage', async () => {
    localStorage.setItem('user-theme', 'light')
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
    expect(localStorage.getItem('user-theme')).toBe('light')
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
