window.addEventListener('message', (event) => {
  if (!event.data) return
  if      ( event.data.type === 'TOGGLE_THEME'       ) document.documentElement.setAttribute('theme', event.data.theme)
  else if ( event.data.type === 'TOGGLE_LINE_NUMBERS') document.body.classList.toggle('line-numbers', event.data.lineNumbers)
  else if ( event.data.type === 'TOGGLE_FUNCS'       ) {
    const checkboxes  = document.querySelectorAll('.func input[type="checkbox"]')
    const shouldCheck = [...checkboxes].some(b => !b.checked)
    for (const b of checkboxes) b.checked = shouldCheck
  }
})

window.parent.postMessage({ type: 'READY' }, location.protocol === 'file:' ? '*' : location.origin)
