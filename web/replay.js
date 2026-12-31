// Offsets are byte counts. Decode UTF-8 only after joining the binary strings.
// Reconnect snapshots overlap the live stream and can be smaller than the
// conversation already visible in this tab.
export function mergeReplay(prior, frame, chunk) {
  const limit = frame.OneShot ? 256 * 1024 : 32 * 1024
  const end = frame.Offset + chunk.length
  let output = chunk
  if (
    prior &&
    prior.Tool === frame.Tool &&
    prior.Profile === frame.Profile &&
    !!prior.OneShot === !!frame.OneShot
  ) {
    const start = frame.Offset - prior.Offset
    const overlap = prior.Output.length - start
    if (
      start >= 0 &&
      overlap >= 0 &&
      overlap <= chunk.length &&
      (!overlap || prior.Output.slice(start) === chunk.slice(0, overlap))
    ) {
      output = prior.Output + chunk.slice(overlap)
    }
  }
  output = output.slice(-limit)
  return { Output: output, Offset: end - output.length }
}
