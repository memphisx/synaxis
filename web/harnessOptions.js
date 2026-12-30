export function harnessOptions(node, tool, profile) {
  const report = node?.Host?.Options?.[tool]
  const models = new Set(report?.Models || [])
  const recent = new Set()
  for (const s of node?.Sessions || []) {
    const model = s.OneShot?.Model
    if (
      s.Tool === tool &&
      s.Profile === profile &&
      s.Status === 'exited' &&
      model &&
      !models.has(model)
    )
      recent.add(model)
  }
  const levels =
    tool === 'Hermes'
      ? []
      : report
        ? report.Efforts || []
        : ['low', 'medium', 'high']
  return {
    models: [...models],
    recent: [...recent].reverse().slice(0, 6),
    efforts: ['Default', ...levels],
  }
}
