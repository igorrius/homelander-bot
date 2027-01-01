/*
 * Reads a QR code from a photo or a camera frame. The reader (jsQR) is loaded with the first read, so pages
 * that never scan don't carry it.
 */

type Source = CanvasImageSource & { width: number; height: number }

/** Longest sides, in pixels, tried on a photo: an engraved tag reads at one size and not at another. */
const photoSides = [1000, 600, 1600, 400]

const load = () => import('jsqr').then((m) => m.default)

function pixels(canvas: HTMLCanvasElement, src: CanvasImageSource, w: number, h: number, side: number): ImageData | null {
  const k = Math.min(1, side / Math.max(w, h))
  canvas.width = Math.max(1, Math.round(w * k))
  canvas.height = Math.max(1, Math.round(h * k))
  const ctx = canvas.getContext('2d', { willReadFrequently: true })
  if (!ctx) return null
  ctx.drawImage(src, 0, 0, canvas.width, canvas.height)
  return ctx.getImageData(0, 0, canvas.width, canvas.height)
}

/** The text of the code on a photo, or null when none is seen. Light codes on dark tags are read too. */
export async function readQrPhoto(file: Blob): Promise<string | null> {
  const [jsQR, pic] = await Promise.all([load(), createImageBitmap(file) as Promise<ImageBitmap & Source>])
  const canvas = document.createElement('canvas')
  try {
    for (const side of photoSides) {
      const px = pixels(canvas, pic, pic.width, pic.height, side)
      const found = px && jsQR(px.data, px.width, px.height, { inversionAttempts: 'attemptBoth' })
      if (found?.data) return found.data
    }
    return null
  } finally {
    pic.close()
  }
}

/** Looks for a code in the video several times a second until stopped; onCode is called once. */
export function watchQr(video: HTMLVideoElement, onCode: (text: string) => void): () => void {
  const canvas = document.createElement('canvas')
  let timer: ReturnType<typeof setTimeout> | undefined
  let stopped = false
  void load().then((jsQR) => {
    let turn = 0
    const look = () => {
      if (stopped) return
      if (video.videoWidth > 0) {
        const px = pixels(canvas, video, video.videoWidth, video.videoHeight, turn++ % 2 ? 480 : 800)
        const found = px && jsQR(px.data, px.width, px.height, { inversionAttempts: 'attemptBoth' })
        if (found?.data) {
          stopped = true
          onCode(found.data)
          return
        }
      }
      timer = setTimeout(look, 150)
    }
    look()
  })
  return () => {
    stopped = true
    clearTimeout(timer)
  }
}
