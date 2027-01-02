import { afterEach, describe, expect, it, vi } from 'vitest'
import { acceptFor, acceptPhotos } from './files'

describe('accept lists for pictures', () => {
  afterEach(() => vi.restoreAllMocks())

  it('asks Android for more than pictures, so that the phone offers the gallery and the camera', () => {
    expect(acceptFor(['image'])).toBe('image/png,image/jpeg,image/webp')
    vi.spyOn(navigator, 'userAgent', 'get').mockReturnValue('Mozilla/5.0 (Linux; Android 15) Chrome/149.0 Mobile')
    for (const list of [acceptFor(['image']), acceptPhotos('image/*')]) expect(list.split(',').some((x) => !x.startsWith('image/'))).toBe(true)
    // With PDF in it the list is mixed already.
    expect(acceptFor()).toBe('image/png,image/jpeg,image/webp,application/pdf')
  })
})
