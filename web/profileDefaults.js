export const colors = {
  Blue: '#4386da',
  Teal: '#15978c',
  Purple: '#975dcc',
  Amber: '#c98212',
  Rose: '#dc5472',
}
export function profileDefaults(node, tool, name) {
  const values = node?.Machine?.Defaults?.[tool]
  return values && Object.hasOwn(values, name) ? values[name] : undefined
}
export function parseDefaults(draft) {
  const { Description, Model, Effort, Color } = draft
  if (
    (draft.StatusProvider &&
      !/^[a-z0-9][a-z0-9_-]{0,47}$/.test(draft.StatusProvider)) ||
    new TextEncoder().encode(Description).length > 240 ||
    (Model && !/^[a-zA-Z0-9][a-zA-Z0-9._:/+-]{0,127}$/.test(Model)) ||
    ![draft.CPUPercent, draft.MemoryMiB].every((raw) => /^\d*$/.test(raw)) ||
    Number(draft.CPUPercent) > 102400 ||
    Number(draft.MemoryMiB) > 16777216
  )
    return
  return {
    ...(draft.StatusProvider ? { StatusProvider: draft.StatusProvider } : {}),
    ...(draft.WatchSignIn ? { WatchSignIn: true } : {}),
    ...(draft.MCPServers?.length ? { MCPServers: [...draft.MCPServers] } : {}),
    ...(draft.Preset ? { Preset: draft.Preset } : {}),
    Description,
    Model,
    Effort: Effort === 'Default' ? '' : Effort,
    Color: Color === 'None' ? '' : Color,
    CPUPercent: Number(draft.CPUPercent),
    MemoryMiB: Number(draft.MemoryMiB),
  }
}
