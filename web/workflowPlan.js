import { parseDocument, stringify } from 'yaml'

function validate(text, limit) {
  if (
    typeof text !== 'string' ||
    !text.trim() ||
    text.includes('\0') ||
    new TextEncoder().encode(text).length > limit
  )
    throw Error('Invalid text or size in plan.')
  return text
}

export function encodePlan(name, tasks) {
  return stringify(
    {
      version: 1,
      name,
      stages: tasks.map((t) => ({
        stage: t.Workflow?.Number ?? t.Number,
        client: t.To,
        requireCommit:
          (t.Workflow?.RequireCommit ?? t.RequireCommit) || undefined,
        instructions: t.Description,
        needs: (t.Workflow?.Needs ?? t.Needs)?.length
          ? (t.Workflow?.Needs ?? t.Needs)
          : undefined,
      })),
    },
    { lineWidth: 0 },
  )
}

export function decodePlan(source) {
  if (new TextEncoder().encode(source).length > 128 * 1024)
    throw Error('Plan must be under 128 KiB.')
  const doc = parseDocument(source, { schema: 'core', strict: true })
  if (doc.errors.length || doc.warnings.length) throw Error('Invalid YAML.')
  const plan = doc.toJS({ maxAliasCount: 0 })
  if (
    plan?.version !== 1 ||
    !Array.isArray(plan.stages) ||
    plan.stages.length < 2 ||
    plan.stages.length > 12 ||
    Object.keys(plan).some((k) => !['version', 'name', 'stages'].includes(k))
  )
    throw Error('Expected a version 1 plan with 2–12 tasks.')
  let previous = 0
  const stages = plan.stages.map((s, index) => {
    if (
      !Number.isInteger(s?.stage) ||
      s.stage < 1 ||
      (s.requireCommit !== undefined &&
        (typeof s.requireCommit !== 'boolean' || s.stage === 1)) ||
      s.stage < previous ||
      s.stage > previous + 1 ||
      typeof s.client !== 'string' ||
      !/^[A-Za-z0-9_-]{1,48}$/.test(s.client) ||
      Object.keys(s).some(
        (k) =>
          ![
            'stage',
            'client',
            'instructions',
            'needs',
            'requireCommit',
          ].includes(k),
      )
    )
      throw Error('Check stage numbers, fields and client names.')
    if (
      s.needs !== undefined &&
      (!Array.isArray(s.needs) ||
        !s.needs.length ||
        new Set(s.needs).size !== s.needs.length ||
        s.needs.some(
          (id) =>
            !Number.isInteger(id) ||
            id < 1 ||
            id > index ||
            plan.stages[id - 1].stage >= s.stage,
        ))
    )
      throw Error(
        'Dependencies must point to distinct tasks in earlier stages.',
      )
    const parallel = s.stage === previous
    previous = s.stage
    return {
      To: s.client,
      Description: validate(s.instructions, 4096),
      Needs: s.needs,
      RequireCommit: s.requireCommit,
      parallel,
    }
  })
  return { name: validate(plan.name, 100), stages }
}
