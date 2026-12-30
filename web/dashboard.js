export const defaultLayout = {
  metrics: true,
  chart: true,
  clients: true,
  compact: false,
  quiet: false,
}
export function readLayouts(raw) {
  const views = []
  let active = ''
  try {
    const saved = JSON.parse(raw)
    if (Array.isArray(saved?.views)) {
      for (const item of saved.views.slice(0, 20)) {
        if (
          typeof item?.name !== 'string' ||
          !item.name.trim() ||
          item.name.length > 48 ||
          views.some((v) => v.name === item.name)
        )
          continue
        const layout = { ...defaultLayout }
        for (const k of Object.keys(layout)) {
          if (typeof item[k] === 'boolean') layout[k] = item[k]
        }
        views.push({ name: item.name, ...layout })
      }
      if (views.some((v) => v.name === saved.active)) active = saved.active
    }
  } catch {}
  return { views, active }
}
