import { thumbHashToRGBA } from 'thumbhash'

const cache = new Map<string, string>()

function decodeBase64(value: string): Uint8Array {
  const bin = atob(value)
  const out = new Uint8Array(bin.length)
  for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i)
  return out
}

export function thumbhashDataUrl(hash?: string): string {
  if (!hash) return ''
  const cached = cache.get(hash)
  if (cached !== undefined) return cached
  let url = ''
  try {
    const { w, h, rgba } = thumbHashToRGBA(decodeBase64(hash))
    const canvas = document.createElement('canvas')
    canvas.width = w
    canvas.height = h
    const ctx = canvas.getContext('2d')
    if (ctx) {
      const data = ctx.createImageData(w, h)
      data.data.set(rgba)
      ctx.putImageData(data, 0, 0)
      url = canvas.toDataURL('image/png')
    }
  } catch {
    url = ''
  }
  cache.set(hash, url)
  return url
}
