// Windows archive drops may expose a File whose native path WebView2 refuses
// to share. Sending that File through postMessageWithAdditionalObjects kills
// the renderer. Stream its content instead; File.name keeps the archive name.

export interface DropEntry {
  file: File | null
  entry: FileSystemEntry | null
}

/** Entries carried by a drop event.
 *
 *  Must be collected synchronously: the DataTransfer is only readable while the
 *  drop event is being dispatched (later reads also lose the file content in
 *  WebView2 — see needsContentStaging). */
export function droppedEntries(event: DragEvent): DropEntry[] {
  const dt = event.dataTransfer
  if (!dt?.types?.includes('Files')) return []
  const entries: DropEntry[] = []
  for (const item of Array.from(dt.items || [])) {
    if (item.kind !== 'file') continue
    entries.push({ file: item.getAsFile(), entry: item.webkitGetAsEntry?.() ?? null })
  }
  if (!entries.length) {
    for (const file of Array.from(dt.files || [])) entries.push({ file, entry: null })
  }
  return entries
}

/** True when a drop must be uploaded from the browser's File *content* instead
 *  of the Wails native path pipe (see stageWindowsFileDrop).
 *
 *  A normal OS drop carries real files: WebView2 binds each File to its native
 *  path, the Wails runtime resolves the paths (common:WindowFilesDropped, routed
 *  by the drop-target element id) and the panes upload straight from disk via
 *  SftpPut — no content copy, real byte counts, recursive folders.
 *
 *  Only virtual drop sources report no size (archive managers, mail clients);
 *  those are exactly the drops whose paths WebView2 refuses to share, and the
 *  ones that crashed the renderer, so they are streamed instead. Folders are
 *  never staged: their File has no content either, and the native route walks
 *  them far more efficiently.
 *
 *  Streamed *real* drops were the "task succeeded but the file is 0 bytes" bug:
 *  the FormData body is not serialized until fetch() runs, i.e. after the drop
 *  event returned and WebView2 released the drag data object, so the staged
 *  copy came back empty — and SftpPut faithfully uploaded 0 bytes with a
 *  success status. */
export function needsContentStaging(event: DragEvent): boolean {
  return droppedEntries(event).some(({ file, entry }) => {
    if (entry?.isDirectory) return false
    // A File that reports no size is the marker for a drop WebView2 cannot
    // back with a native path (a genuinely empty file stages to 0 bytes too).
    return !!file && file.size === 0
  })
}

export function stageWindowsFileDrop(event: DragEvent): Promise<string[]> | null {
  const webview = (window as any).chrome?.webview
  const dt = event.dataTransfer
  if (!webview?.postMessageWithAdditionalObjects || !dt?.types.includes('Files')) return null

  // Must happen synchronously, before Wails' document-level drop listener.
  event.preventDefault()
  event.stopPropagation()

  // DataTransfer is protected once the event returns: capture handles now.
  return stage(droppedEntries(event))
}

async function stage(entries: DropEntry[]): Promise<string[]> {
  if (!entries.length) throw new Error('Unable to read dropped file')
  const body = new FormData()
  function append(file: File, path: string) {
    body.append('path', path)
    // Declared size lets the backend reject a short (truncated/empty) staging
    // instead of uploading a 0-byte source behind a "completed" task.
    body.append('size', String(file.size))
    body.append('file', file, path.split('/').pop()!)
  }
  async function walk(entry: FileSystemEntry, path: string): Promise<void> {
    if (entry.isDirectory) {
      body.append('directory', path)
      const reader = (entry as FileSystemDirectoryEntry).createReader()
      for (;;) {
        const children = await new Promise<FileSystemEntry[]>((resolve, reject) => reader.readEntries(resolve, reject))
        if (!children.length) break
        for (const child of children) await walk(child, `${path}/${child.name}`)
      }
    } else {
      const file = await new Promise<File>((resolve, reject) => (entry as FileSystemFileEntry).file(resolve, reject))
      append(file, path)
    }
  }
  for (const { file, entry } of entries) {
    if (entry?.isDirectory) await walk(entry, entry.name)
    else if (file) append(file, file.name)
    else throw new Error('Unable to read dropped file')
  }
  const response = await fetch('/api/desktop/file-drop', {
    method: 'POST', headers: { 'X-UniTerm-File-Drop': '1' }, body,
  })
  if (!response.ok) throw new Error(await response.text() || 'Unable to stage dropped files')
  return response.json()
}
