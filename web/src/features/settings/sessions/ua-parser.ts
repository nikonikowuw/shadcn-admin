export type DeviceKind = 'mobile' | 'tablet' | 'desktop' | 'unknown'

export interface ParsedUserAgent {
  browser: string
  os: string
  deviceKind: DeviceKind
  label: string
}

export function parseUserAgent(ua: string): ParsedUserAgent {
  const trimmed = ua.trim()
  if (!trimmed) {
    return { browser: '', os: '', deviceKind: 'unknown', label: '' }
  }

  let browser = ''
  if (/Edg\//i.test(trimmed)) browser = 'Edge'
  else if (/OPR\/|Opera/i.test(trimmed)) browser = 'Opera'
  else if (/Firefox\//i.test(trimmed)) browser = 'Firefox'
  else if (/Chrome\/|CriOS\//i.test(trimmed)) browser = 'Chrome'
  else if (/Safari\//i.test(trimmed)) browser = 'Safari'
  else if (/curl\//i.test(trimmed)) browser = 'curl'

  let os = ''
  let deviceKind: DeviceKind = 'desktop'

  if (/iPad/i.test(trimmed)) {
    os = 'iPadOS'
    deviceKind = 'tablet'
  } else if (/iPhone/i.test(trimmed)) {
    os = 'iOS'
    deviceKind = 'mobile'
  } else if (/Android/i.test(trimmed)) {
    os = 'Android'
    deviceKind = /Mobile/i.test(trimmed) ? 'mobile' : 'tablet'
  } else if (/Mac OS X|Macintosh/i.test(trimmed)) {
    os = 'macOS'
  } else if (/Windows/i.test(trimmed)) {
    os = 'Windows'
  } else if (/Linux/i.test(trimmed)) {
    os = 'Linux'
  }

  if (!browser && !os) {
    return {
      browser: '',
      os: '',
      deviceKind: 'unknown',
      label: trimmed.length > 48 ? `${trimmed.slice(0, 48)}...` : trimmed,
    }
  }

  const label = [browser, os].filter(Boolean).join(' · ')
  return { browser, os, deviceKind, label }
}
