import type { Section } from './types'

type Anchor = { index: number; id: string; label: string }

/**
 * The commands of a section, for the contents: "fdsync repo drop [DIR]"
 * is labelled "repo drop" and gets the id "<section>--repo-drop".
 */
export function commandAnchors(s: Section): Anchor[] {
  const out: Anchor[] = []
  const used = new Set<string>()
  s.blocks.forEach((b, index) => {
    if (b.t !== 'cmd') return
    const words = b.usage.trim().split(/\s+/)
    const program = words.shift() ?? ''
    const sub: string[] = []
    for (const w of words) {
      if (!/^[a-z][a-z0-9-]*$/.test(w)) break
      sub.push(w)
    }
    const label = sub.length > 0 ? sub.join(' ') : program
    let id = `${s.id}--${(sub.length > 0 ? sub.join('-') : program).replace(/[^\w-]/g, '-')}`
    while (used.has(id)) id += '-'
    used.add(id)
    out.push({ index, id, label })
  })
  return out
}
