import { describe, expect, it } from 'vitest'
// @ts-expect-error The project carries no type definitions for Node; the tests run in it and read the file there.
import { readFileSync } from 'node:fs'
import { COMPARE_COLORS, COMPARE_MAX_HOSTS } from '../defaults'
import { inputClass } from './Feedback'

// The test runner hands style sheets to a test empty, so the file is read from the disk.
const css: string = readFileSync('src/ui/theme.css', 'utf8')

/** The custom properties of one block of the theme file. */
function tokens(block: RegExp): Record<string, string> {
  const body = block.exec(css)?.[1] ?? ''
  return Object.fromEntries([...body.matchAll(/--([a-z-]+):\s*(#[0-9a-f]{6})\s*;/g)].map((m) => [m[1]!, m[2]!]))
}
const light = tokens(/:root \{([^}]+)\}/)
const dark = tokens(/:root\[data-theme='dark'\] \{([^}]+)\}/)
const systemDark = tokens(/:root:not\(\[data-theme\]\) \{([^}]+)\}/)

function luminance(hex: string): number {
  const [r, g, b] = [1, 3, 5].map((i) => {
    const c = parseInt(hex.slice(i, i + 2), 16) / 255
    return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4
  })
  return 0.2126 * r! + 0.7152 * g! + 0.0722 * b!
}
function contrast(a: string, b: string): number {
  const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x)
  return (hi! + 0.05) / (lo! + 0.05)
}

describe('the theme', () => {
  it('draws the border of a field with a contrast of 3 to 1 against its ground and the page', () => {
    expect(inputClass.split(' ')).toContain('border-field')
    for (const [name, set] of [['light', light], ['dark', dark]] as const) {
      expect(set.field, `${name} has no --field`).toBeTruthy()
      expect(contrast(set.field!, set.card!), `${name}: field on card`).toBeGreaterThanOrEqual(3)
      expect(contrast(set.field!, set.background!), `${name}: field on background`).toBeGreaterThanOrEqual(3)
    }
  })

  it('gives white text on a red area a contrast of 4.5 to 1', () => {
    for (const [name, set] of [['light', light], ['dark', dark]] as const) {
      expect(contrast(set['bad-fill']!, '#ffffff'), name).toBeGreaterThanOrEqual(4.5)
    }
    for (const file of ['src/ui/Button.tsx', 'src/ui/Controls.tsx']) {
      expect(readFileSync(file, 'utf8'), file).not.toMatch(/bg-bad-dot text-white/)
    }
  })

  it('keeps every line of a comparison readable on both grounds', () => {
    expect(COMPARE_COLORS.length).toBeGreaterThanOrEqual(COMPARE_MAX_HOSTS)
    for (const c of COMPARE_COLORS) for (const set of [light, dark]) expect(contrast(c, set.card!), c).toBeGreaterThanOrEqual(3)
  })

  it('sets the same dark values for the stored choice and for the system setting', () => {
    expect(systemDark).toEqual(dark)
  })
})
