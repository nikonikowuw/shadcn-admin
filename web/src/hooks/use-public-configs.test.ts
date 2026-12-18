import { describe, expect, it } from 'vitest'
import { parsePublicConfigs } from './use-public-configs'

describe('parsePublicConfigs', () => {
  it('returns safe defaults when response is empty or missing', () => {
    expect(parsePublicConfigs(undefined, 'Tianshu')).toEqual({
      siteName: 'Tianshu',
      registrationEnabled: true,
      passwordMinLength: 8,
    })
  })

  it('parses valid public overrides case-insensitively', () => {
    expect(
      parsePublicConfigs(
        [
          { key: 'SITE.NAME', value: 'Acme Console', value_type: 'string' },
          {
            key: 'feature.registration_enabled',
            value: 'false',
            value_type: 'boolean',
          },
          {
            key: 'security.password_min_length',
            value: '14',
            value_type: 'number',
          },
        ],
        'Tianshu'
      )
    ).toEqual({
      siteName: 'Acme Console',
      registrationEnabled: false,
      passwordMinLength: 14,
    })
  })

  it('clamps password_min_length into [8, 72] and falls back for non-integers', () => {
    expect(
      parsePublicConfigs(
        [
          {
            key: 'security.password_min_length',
            value: '4',
            value_type: 'number',
          },
        ],
        'Tianshu'
      ).passwordMinLength
    ).toBe(8)

    expect(
      parsePublicConfigs(
        [
          {
            key: 'security.password_min_length',
            value: '128',
            value_type: 'number',
          },
        ],
        'Tianshu'
      ).passwordMinLength
    ).toBe(72)

    expect(
      parsePublicConfigs(
        [
          {
            key: 'security.password_min_length',
            value: '12.5',
            value_type: 'number',
          },
        ],
        'Tianshu'
      ).passwordMinLength
    ).toBe(8)
  })
})
