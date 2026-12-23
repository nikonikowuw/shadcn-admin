import { afterEach, expect, it } from 'vitest'
import { render } from 'vitest-browser-react'
import { userEvent } from 'vitest/browser'
import { getCookie, removeCookie } from '@/lib/cookies'
import { FontProvider } from '@/context/font-provider'
import { ThemeProvider } from '@/context/theme-provider'
import { AppearanceForm } from './appearance-form'

afterEach(() => {
  removeCookie('font')
  document.documentElement.classList.remove('font-manrope')
})

it('saves a font without overriding the system theme', async () => {
  const screen = await render(
    <ThemeProvider>
      <FontProvider>
        <AppearanceForm />
      </FontProvider>
    </ThemeProvider>
  )
  await userEvent.selectOptions(
    screen.getByRole('combobox', { name: 'Font' }),
    'manrope'
  )
  await userEvent.click(
    screen.getByRole('button', { name: 'Update preferences' })
  )
  await expect.poll(() => getCookie('font')).toBe('manrope')
  expect(document.documentElement.classList.contains('font-manrope')).toBe(true)
})
