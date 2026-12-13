// CSV cell serialisation for exports that carry data the app does not control
// (remote command output, database cells, reverse-DNS host names, packet
// fields). Two jobs:
//
//  1. RFC 4180 quoting (comma/quote/CR/LF).
//  2. Formula neutralisation: a cell starting with `=`, `+`, `-`, `@` (or a
//     leading tab/CR) is evaluated as a formula by Excel/LibreOffice/Sheets,
//     so a remote line like `=cmd|'/c calc'!A1` executes in the operator's
//     spreadsheet. Those cells get a leading apostrophe, which spreadsheets
//     treat as "text" and hide. Plain numbers keep their shape, so a negative
//     value is not turned into text (F-a486002974, X-00bff559c4,
//     F-559b136e01).

const PLAIN_NUMBER = /^-?\d+(\.\d+)?([eE][-+]?\d+)?$/

/** csvCell renders one value as a safe CSV field. */
export function csvCell(value: unknown): string {
  if (value === null || value === undefined) return ''
  let s = String(value)
  if (s === '') return ''
  if (!PLAIN_NUMBER.test(s) && /^[=+\-@\t\r]/.test(s)) {
    s = "'" + s
  }
  return /[",\n\r]/.test(s) ? '"' + s.replace(/"/g, '""') + '"' : s
}

/** csvRow joins values with commas. */
export function csvRow(values: unknown[]): string {
  return values.map(csvCell).join(',')
}
