import { describe, it, expect } from 'vitest'
import { quoteShellArg, stripControlChars } from './shellQuote'

// Regression (2026-12-12 audit F-979ac79a5f / F-d73170874c / F-e4dcdccea5):
// a path typed at a prompt must be one quoted argument, with control characters
// removed so it cannot submit the line or run a second command.
describe('shellQuote', () => {
  it('strips control characters but keeps tabs', () => {
    expect(stripControlChars('a\rb\nc\x1bd\te')).toBe('abcd\te')
  })

  it('POSIX single-quotes an argument with metacharacters', () => {
    expect(quoteShellArg('/tmp/a b')).toBe("'/tmp/a b'")
    expect(quoteShellArg('/tmp/$(id)')).toBe("'/tmp/$(id)'")
    expect(quoteShellArg('/tmp/`id`')).toBe("'/tmp/`id`'")
    expect(quoteShellArg("/tmp/it's")).toBe("'/tmp/it'\\''s'")
  })

  it('never lets a newline through (it would submit the line)', () => {
    const out = quoteShellArg('/tmp/a\rb\nrm -rf ~')
    expect(out).not.toMatch(/[\r\n]/)
    expect(out).toBe("'/tmp/abrm -rf ~'")
  })

  it('quotes for cmd.exe and PowerShell by their own rules', () => {
    expect(quoteShellArg('C:\\a b\\x.txt', 'C:\\Windows\\System32\\cmd.exe')).toBe('"C:\\a b\\x.txt"')
    expect(quoteShellArg("C:\\it's.txt", 'pwsh.exe')).toBe("'C:\\it''s.txt'")
  })
})
