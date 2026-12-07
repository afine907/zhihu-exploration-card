import { CARD_FACE_COVER_SIZES, coverSrcSet } from './cover'

const COVER_WAIT_MS = 10_000

/** Return the actual decoded image node for the card face to mount. */
export function loadDrawCover(src: string): Promise<HTMLImageElement | null> {
  return new Promise(resolve => {
    const image = new Image(941, 1672)
    let settled = false
    const finish = (ready: boolean) => {
      if (settled) return
      settled = true
      clearTimeout(timeout)
      image.onload = null
      image.onerror = null
      if (!ready) {
        image.removeAttribute('srcset')
        image.removeAttribute('src')
      }
      resolve(ready ? image : null)
    }
    const timeout = setTimeout(() => finish(false), COVER_WAIT_MS)
    image.fetchPriority = 'high'
    image.onload = () => {
      if (!image.decode) {
        finish(image.naturalWidth > 0)
        return
      }
      image.decode().then(() => finish(image.naturalWidth > 0), () => finish(false))
    }
    image.onerror = () => finish(false)
    image.sizes = CARD_FACE_COVER_SIZES
    image.srcset = coverSrcSet(src) ?? ''
    image.src = src
  })
}
