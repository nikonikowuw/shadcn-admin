import { describe, expect, it } from 'vitest'
import { sanitizeRedirectPath } from './api'

describe('sanitizeRedirectPath', () => {
  it('allows relative in-app paths', () => {
    expect(sanitizeRedirectPath('/users?page=2#top')).toBe('/users?page=2#top')
    expect(sanitizeRedirectPath('/')).toBe('/')
  })

  it('rejects protocol-relative, backslash, control-char, and external URLs', () => {
    expect(sanitizeRedirectPath(undefined)).toBe('/')
    expect(sanitizeRedirectPath('//evil.example')).toBe('/')
    expect(sanitizeRedirectPath('/\\evil.example')).toBe('/')
    expect(
      sanitizeRedirectPath('/users\r\nLocation: https://evil.example')
    ).toBe('/')
    expect(sanitizeRedirectPath('https://evil.example')).toBe('/')
  })
})
