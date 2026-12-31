// Runs inside the browser on both the production dashboard and offline design.
export async function checkIcons() {
  const marks = [...document.querySelectorAll('.provider-mark')].filter(
    (el) => el.getBoundingClientRect().width > 0,
  )
  for (const mark of marks) {
    const tile = mark.querySelector('.hd-squircle')
    const art = tile?.querySelector('img, svg')
    if (!art) throw Error('Missing provider artwork')
    if (art instanceof HTMLImageElement) await art.decode()
    const a = art.getBoundingClientRect()
    const t = tile.getBoundingClientRect()
    if (
      Math.abs(a.left + a.width / 2 - t.left - t.width / 2) > 1 ||
      Math.abs(a.top + a.height / 2 - t.top - t.height / 2) > 1 ||
      a.width < t.width / 2 ||
      a.height < t.height / 2 ||
      a.width > t.width ||
      a.height > t.height
    )
      throw Error(
        'Misaligned provider artwork near ' +
          mark.parentElement.innerText.slice(0, 70),
      )
  }
  if (document.querySelector('button button'))
    throw Error('Nested button in dashboard')
  return marks.length
}
