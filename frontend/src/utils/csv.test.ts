import { describe, it, expect } from 'vitest'
import { csvCell, csvRow } from './csv'

// Regression (2026-12-12 audit F-a486002974 / X-00bff559c4 / F-559b136e01): a
// cell whose text the app does not control must not become a spreadsheet
// formula.
describe('csvCell', () => {
  it('neutralises formula triggers from remote data', () => {
    expect(csvCell('=HYPERLINK("http://x","click")')).toBe(`"'=HYPERLINK(""http://x"",""click"")"`)
    expect(csvCell('=cmd|calc')).toBe(`'=cmd|calc`)
    expect(csvCell('+1+1')).toBe(`'+1+1`)
    expect(csvCell('@SUM(A1)')).toBe(`'@SUM(A1)`)
    expect(csvCell('\tx')).toBe(`'\tx`)
  })

  it('keeps plain numbers untouched', () => {
    expect(csvCell(-42)).toBe('-42')
    expect(csvCell('-3.5e2')).toBe('-3.5e2')
    expect(csvCell(7)).toBe('7')
  })

  it('keeps RFC 4180 quoting', () => {
    expect(csvCell('a,b')).toBe('"a,b"')
    expect(csvCell('say "hi"')).toBe('"say ""hi"""')
    expect(csvCell('line1\nline2')).toBe('"line1\nline2"')
    expect(csvCell(null)).toBe('')
  })

  it('quotes a neutralised cell that also carries a comma', () => {
    expect(csvCell('=a,b')).toBe(`"'=a,b"`)
    expect(csvRow(['ok', '=bad', 3])).toBe(`ok,'=bad,3`)
  })
})
