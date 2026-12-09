// The Windows drop route: a real OS drop carries native paths, so it must go
// through the Wails pipe (upload by absolute path). Only drops whose Files
// report no size (virtual sources: archive managers, mail clients) are streamed
// through /api/desktop/file-drop — streaming a real drop produced empty staging
// copies, i.e. transfers that reported success with a 0-byte remote file.

import { describe, expect, it } from 'vitest'
import { droppedEntries, needsContentStaging } from './desktopFileDrop'

type Item = { kind: string; getAsFile: () => { size: number } | null; webkitGetAsEntry?: () => { isDirectory: boolean } | null }

function dropEvent(
  entries: { size: number; dir?: boolean }[],
  types: string[] = ['Files'],
): DragEvent {
  const items: Item[] = entries.map(e => ({
    kind: 'file',
    getAsFile: () => (e.dir ? { size: 0 } : { size: e.size }),
    webkitGetAsEntry: () => (e.dir ? { isDirectory: true } : { isDirectory: false }),
  }))
  return { dataTransfer: { types, items, files: [] } } as unknown as DragEvent
}

describe('droppedEntries', () => {
  it('collects file items', () => {
    expect(droppedEntries(dropEvent([{ size: 3 }]))).toHaveLength(1)
  })

  it('ignores non-file drags', () => {
    expect(droppedEntries(dropEvent([{ size: 3 }], ['application/x-sftp']))).toEqual([])
  })
})

describe('needsContentStaging', () => {
  it('keeps a normal file drop on the native path route', () => {
    expect(needsContentStaging(dropEvent([{ size: 1024 }]))).toBe(false)
  })

  it('keeps a folder drop on the native path route', () => {
    expect(needsContentStaging(dropEvent([{ size: 0, dir: true }]))).toBe(false)
  })

  it('stages a drop whose File reports no size', () => {
    expect(needsContentStaging(dropEvent([{ size: 1024 }, { size: 0 }]))).toBe(true)
  })

  it('is inactive for internal drags', () => {
    expect(needsContentStaging(dropEvent([{ size: 0 }], ['application/sftp-file']))).toBe(false)
  })
})
