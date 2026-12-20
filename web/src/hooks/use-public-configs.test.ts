import { describe, expect, it } from 'vitest'
import {
  getPasswordPolicyViolations,
  parsePublicConfigs,
} from './use-public-configs'

describe('parsePublicConfigs', () => {
  it('returns safe defaults when response is empty or missing', () => {
    expect(parsePublicConfigs(undefined, 'Tianshu')).toEqual({
      siteName: 'Tianshu',
      registrationEnabled: true,
      passwordMinLength: 8,
      passwordPolicy: {
        minLength: 8,
        requireUppercase: false,
        requireLowercase: false,
        requireDigit: false,
        requireSymbol: false,
      },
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
          {
            key: 'security.password_require_uppercase',
            value: 'true',
            value_type: 'boolean',
          },
          {
            key: 'security.password_require_digit',
            value: 'true',
            value_type: 'boolean',
          },
        ],
        'Tianshu'
      )
    ).toEqual({
      siteName: 'Acme Console',
      registrationEnabled: false,
      passwordMinLength: 14,
      passwordPolicy: {
        minLength: 14,
        requireUppercase: true,
        requireLowercase: false,
        requireDigit: true,
        requireSymbol: false,
      },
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

  it('reports missing password complexity character classes', () => {
    expect(
      getPasswordPolicyViolations('abc', {
        minLength: 8,
        requireUppercase: true,
        requireLowercase: true,
        requireDigit: true,
        requireSymbol: true,
      })
    ).toEqual(['uppercase', 'digit', 'symbol'])

    expect(
      getPasswordPolicyViolations('Abc1!', {
        minLength: 8,
        requireUppercase: true,
        requireLowercase: true,
        requireDigit: true,
        requireSymbol: true,
      })
    ).toEqual([])
  })
})
