import { copyToClipboard, Notify } from 'quasar'

export async function copyText(text) {
  try {
    await copyToClipboard(text)
    Notify.create({ message: 'Copied', timeout: 1000 })
  } catch {
    Notify.create('Clipboard unavailable. Select the text to copy it manually.')
  }
}
