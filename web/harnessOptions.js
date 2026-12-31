export function harnessOptions(node, tool, profile) {
  const report = node?.Host?.Options?.[tool]
  const check = node?.Check
  const catalogue =
    check?.State === 'confirmed' &&
    check.Tool === tool &&
    check.Profile === profile &&
    check.Models?.length
      ? check.Models
      : null
  const models = new Set(catalogue || report?.Models || [])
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
    ...(catalogue ? { catalogue: true } : {}),
    models: [...models],
    recent: [...recent].reverse().slice(0, 6),
    efforts: ['Default', ...levels],
  }
}
