import { afterEach, describe, expect, it, vi } from 'vitest'
import { loadDrawCover } from '../drawCover'

class TestImage {
  naturalWidth = 480
  onload: (() => void) | null = null
  onerror: (() => void) | null = null
  removeAttribute = vi.fn()
  decode = vi.fn<() => Promise<void>>()
}

function nextImage() {
  const image = new TestImage()
  vi.stubGlobal('Image', vi.fn(function () { return image }))
  return image
}

afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

describe('draw cover readiness', () => {
  it('keeps the result pending after load until decode, then hands back that same node', async () => {
    vi.useFakeTimers()
    const image = nextImage()
    let finishDecode!: () => void
    image.decode.mockReturnValue(new Promise(resolve => { finishDecode = resolve }))
    const ready = vi.fn()
    const result = loadDrawCover('/illustrations/14/cover.webp').then(ready)

    await vi.advanceTimersByTimeAsync(1_200)
    expect(ready).not.toHaveBeenCalled()
    image.onload?.()
    await vi.advanceTimersByTimeAsync(500)
    expect(ready).not.toHaveBeenCalled()
    finishDecode()
    await result
    expect(ready).toHaveBeenCalledOnce()
    expect(ready).toHaveBeenCalledWith(image)
  })

  it('signals failure to the text layout if the image cannot load', async () => {
    const image = nextImage()
    const result = loadDrawCover('/illustrations/14/cover.webp')
    image.onerror?.()
    await expect(result).resolves.toBeNull()
  })

  it('ends a stalled request without ever identifying its image as ready', async () => {
    vi.useFakeTimers()
    const image = nextImage()
    const result = loadDrawCover('/illustrations/14/cover.webp')
    await vi.advanceTimersByTimeAsync(10_000)
    await expect(result).resolves.toBeNull()
    expect(image.removeAttribute).toHaveBeenCalledWith('src')
  })
})
