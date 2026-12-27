// Ranks entries of the command palette for what was typed. Text that contains what was typed comes first: at the start
// of a word before the middle of one, the name before the hint such as an address. Letters that only appear in order
// ("gdns" for "Google DNS") are a last resort: they have to start words, and they count in the name alone.

export interface Rankable { text: string; hint?: string }

const BREAK = /[\s\-_.(/]/

/** How well the text contains the words; 0 when one of them is missing. */
function contains(words: string[], text: string): number {
  const s = text.toLowerCase()
  let total = 0
  for (const w of words) {
    const at = s.indexOf(w)
    if (at < 0) return 0
    let start = at
    while (start > 0 && !BREAK.test(s[start - 1]!)) start = s.indexOf(w, start + 1)
    total += start >= 0 ? 100 - Math.min(start, 20) : 60 - Math.min(at, 20)
  }
  return total / words.length
}

/** True when the letters follow each other in the text and each one starts a word or directly follows the one before. */
function abbreviates(query: string, text: string): boolean {
  const s = text.toLowerCase()
  const from = (q: number, at: number): boolean => {
    if (q === query.length) return true
    for (let j = at; j < s.length; j++) {
      if (s[j] !== query[q]) continue
      if ((j === at && q > 0) || j === 0 || BREAK.test(s[j - 1]!)) if (from(q + 1, j + 1)) return true
    }
    return false
  }
  return from(0, 0)
}

/** The items that match, best first; for an empty query all of them in their order. */
export function rankItems<T extends Rankable>(query: string, items: T[]): T[] {
  const q = query.trim().toLowerCase()
  if (!q) return items
  const words = q.split(/\s+/)
  return items
    .map((item, index) => ({ item, index, s: contains(words, item.text) || contains(words, `${item.text} ${item.hint ?? ''}`) / 2 || (words.length === 1 && abbreviates(q, item.text) ? 10 : 0) }))
    .filter((x) => x.s > 0)
    .sort((a, b) => b.s - a.s || a.index - b.index)
    .map((x) => x.item)
}
