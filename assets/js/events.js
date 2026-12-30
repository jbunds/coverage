const store = {
  get(key, fallback) { try { return localStorage.getItem(key) ?? fallback } catch { return fallback } },
  set(key, value)    { try {        localStorage.setItem(key, value)      } catch {                 } },
}

const codeFrame    = document.getElementById('code')
const targetOrigin = location.protocol === 'file:' ? '*' : location.origin

const applyTheme = (theme) => {
  document.documentElement.setAttribute('theme', theme)
  store.set('theme', theme)
  codeFrame.contentWindow?.postMessage({ theme, type: 'TOGGLE_THEME' }, targetOrigin)
}

const applyLineNumbers = (on) => {
  document.documentElement.setAttribute('line-numbers', on ? '1' : '0')
  store.set('line-numbers', on ? '1' : '0')
  codeFrame.contentWindow?.postMessage({ lineNumbers: on, type: 'TOGGLE_LINE_NUMBERS' }, targetOrigin)
}

// initial page load
applyTheme(store.get('theme', 'dark'))
applyLineNumbers(store.get('line-numbers', '1') === '1')

// subsequent iframe navigations (child posts READY)
window.addEventListener('message', (event) => {
  if (event.data?.type !== 'READY') return
  applyTheme(document.documentElement.getAttribute('theme') || 'dark')
  applyLineNumbers(document.documentElement.getAttribute('line-numbers') !== '0')
})

document.getElementById('theme').addEventListener('click', () => {
  applyTheme(document.documentElement.getAttribute('theme') === 'dark' ? 'light' : 'dark')
})

document.getElementById('tree-btn').addEventListener('click', () => {
  document.body.classList.toggle('hidden')
})

const syncExpandButtonText = () => {
  document.getElementById('expand').textContent = document.querySelector('.tree input[type="checkbox"]:checked') ? 'collapse' : 'expand'
}

document.querySelector('.tree').addEventListener('change', syncExpandButtonText)

document.getElementById('expand').addEventListener('click', () => {
  const shouldExpand = !document.querySelector('.tree input[type="checkbox"]:checked')
  document.querySelectorAll('.tree input[type="checkbox"]').forEach(cb => { cb.checked = shouldExpand })
  syncExpandButtonText()
})

document.querySelector('.dropdown-menu')?.addEventListener('click', (e) => {
  const targetID = e.target.closest('.dropdown-link')?.getAttribute('data-for')
  if (!targetID) return
  document.querySelectorAll('.tree input[type="checkbox"]').forEach(cb => { cb.checked = false }) // uncheck all checkboxes, then re-check target + ancestors
  let el = document.getElementById(targetID)?.closest('li')
  while (el) {
    el.querySelector(':scope > input').checked = true
    el = el.parentElement?.closest('li')
  }
  document.getElementById('modules-menu').checked = false
  syncExpandButtonText()
})

const wrapper = document.querySelector('.dropdown-wrapper')

wrapper?.addEventListener('mouseleave', () => {
  document.getElementById('modules-menu').checked = false
})

document.addEventListener('click', (e) => {
  if (wrapper && !wrapper.contains(e.target)) {
    document.getElementById('modules-menu').checked = false
  }
})

document.addEventListener('keydown', (e) => {
  if (e.key === 'Escape') {
    document.getElementById('modules-menu').checked = false
  }
})

document.getElementById('lines').addEventListener('click', () => {
  applyLineNumbers(document.documentElement.getAttribute('line-numbers') !== '1')
})

document.getElementById('funcs').addEventListener('click', () => {
  codeFrame.contentWindow?.postMessage({ type: 'TOGGLE_FUNCS' }, targetOrigin)
})
