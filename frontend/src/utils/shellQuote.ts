// Quoting for text typed into a live terminal.
//
// Two separate hazards, both reachable from names the app does not control (an
// OS file-drop path can contain anything the filesystem allows, and a remote
// file name is chosen by the remote host):
//
//  1. Shell metacharacters: an unquoted path containing a space, `;`, `$(...)`,
//     backticks, `&` or a newline is executed by the shell instead of being
//     typed as an argument.
//  2. Control characters: a name containing CR/LF/ESC would be interpreted by
//     the terminal driver (ICRNL turns CR into Enter) — i.e. it can submit the
//     line or run a second command even inside quotes.
//
// stripControlChars removes (2) before quoting, and quoteShellArg handles (1)
// with the quoting rule of the shell that will receive the text.

/** Remove control characters except tab (filenames never legitimately contain them). */
export function stripControlChars(value: string): string {
  // eslint-disable-next-line no-control-regex
  return value.replace(/[\u0000-\u0008\u000A-\u001F\u007F]/g, '')
}

/**
 * Quote one argument for the given shell.
 *
 * - cmd.exe: double quotes (internal quotes are stripped by the caller-side
 *   control-character pass; cmd has no reliable escape inside quotes).
 * - PowerShell: single quotes with '' doubling.
 * - everything else (sh/bash/zsh/dash/fish/WSL/unknown): POSIX single quotes
 *   with '\'' for an embedded quote.
 */
export function quoteShellArg(value: string, shellPath?: string): string {
  const v = stripControlChars(value)
  if (v === '') return "''"
  const lower = (shellPath || '').toLowerCase()
  if (lower.endsWith('cmd.exe') || lower.includes('command.com')) {
    return `"${v.replace(/"/g, '')}"`
  }
  if (lower.includes('powershell') || lower.includes('pwsh')) {
    return `'${v.replace(/'/g, "''")}'`
  }
  return `'${v.replace(/'/g, "'\\''")}'`
}
