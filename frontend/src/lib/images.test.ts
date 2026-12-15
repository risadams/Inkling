import { describe, expect, it } from 'vitest'
import { imagesSaid } from './images'

describe('imagesSaid', () => {
  it('says nothing of a message with no remote image', () => {
    expect(imagesSaid({ blocked: 0, trackers: 0, shown: 0 }, false, false)).toEqual({ line: '', offer: false })
  })
  it('offers to show blocked images, naming the trackers that would stay blocked', () => {
    expect(imagesSaid({ blocked: 1, trackers: 0, shown: 0 }, false, false)).toEqual({ line: '1 remote image blocked.', offer: true })
    expect(imagesSaid({ blocked: 5, trackers: 2, shown: 0 }, false, false)).toEqual({ line: '3 remote images blocked, and 2 trackers.', offer: true })
  })
  it('offers nothing when every image blocked is a tracker', () => {
    expect(imagesSaid({ blocked: 1, trackers: 1, shown: 0 }, false, false)).toEqual({ line: '1 tracker blocked.', offer: false })
  })
  it('says what was shown, what could not be fetched and what stayed blocked', () => {
    expect(imagesSaid({ blocked: 2, trackers: 2, shown: 4 }, true, false)).toEqual({ line: '4 remote images shown. 2 trackers stayed blocked.', offer: false })
    expect(imagesSaid({ blocked: 3, trackers: 1, shown: 1 }, true, false)).toEqual({ line: "1 remote image shown. 2 couldn't be fetched. 1 tracker stayed blocked.", offer: true })
    expect(imagesSaid({ blocked: 2, trackers: 0, shown: 0 }, true, false)).toEqual({ line: "2 remote images couldn't be fetched.", offer: true })
  })
  it('never offers to show images in encrypted mail', () => {
    expect(imagesSaid({ blocked: 3, trackers: 1, shown: 0 }, false, true)).toEqual({ line: '3 remote images were blocked. They stay blocked in encrypted mail.', offer: false })
  })
})
