import { describe, expect, it } from 'vitest'
import { formatFileSize } from './api'

describe('formatFileSize', () => {
  it('handles non-finite and non-positive byte values safely', () => {
    expect(formatFileSize(0)).toBe('0 B')
    expect(formatFileSize(-128)).toBe('0 B')
    expect(formatFileSize(Number.NaN)).toBe('0 B')
    expect(formatFileSize(Number.POSITIVE_INFINITY)).toBe('0 B')
    expect(formatFileSize(Number.NEGATIVE_INFINITY)).toBe('0 B')
  })

  it('formats byte, KB, MB, and GB boundaries cleanly', () => {
    expect(formatFileSize(512.9)).toBe('512 B')
    expect(formatFileSize(1024)).toBe('1.0 KB')
    expect(formatFileSize(1536)).toBe('1.5 KB')
    expect(formatFileSize(10 * 1024)).toBe('10 KB')
    expect(formatFileSize(2 * 1024 * 1024)).toBe('2.0 MB')
    expect(formatFileSize(3 * 1024 * 1024 * 1024)).toBe('3.0 GB')
  })
})
