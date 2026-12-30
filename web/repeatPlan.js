// Expand the loop in the editor so reviewers can inspect every task.
export function repeatPlan(stages) {
  const count = stages.length
  if (count < 2 || count * 2 > 12) throw Error('Expected 2–6 tasks.')
  const barrier = Array.from({ length: count }, (_, i) => i + 1)
  let firstGroup = true
  return stages.concat(
    stages.map((stage, i) => {
      if (i && !stage.parallel) firstGroup = false
      return {
        ...stage,
        parallel: !!i && stage.parallel,
        RequireCommit: !firstGroup && !!stage.RequireCommit,
        Needs: firstGroup
          ? barrier.slice()
          : stage.Needs?.map((id) => id + count),
      }
    }),
  )
}
