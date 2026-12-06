/**
 * Items with slash-separated paths, nested by directory. Single-child
 * directory chains are compacted into one node ("src/components"), the way a
 * code-review file tree shows them.
 */
export type PathDir<T> = {
  /** unique within the tree: the root key plus the full directory path */
  key: string
  /** this level's name; compacted chains read "a/b/c" */
  name: string
  dirs: PathDir<T>[]
  /** items directly in this directory */
  files: T[]
  /** every item at or below this directory */
  items: T[]
}

export function buildPathTree<T extends { path: string }>(
  rootKey: string,
  items: T[]
): PathDir<T> {
  const root: PathDir<T> = {
    key: rootKey,
    name: '',
    dirs: [],
    files: [],
    items: [],
  }
  const index = new Map<string, PathDir<T>>()
  for (const it of items) {
    const parts = it.path.split('/').filter(Boolean)
    let d = root
    d.items.push(it)
    for (const p of parts.slice(0, -1)) {
      const key = `${d.key}/${p}`
      let next = index.get(key)
      if (!next) {
        next = { key, name: p, dirs: [], files: [], items: [] }
        index.set(key, next)
        d.dirs.push(next)
      }
      next.items.push(it)
      d = next
    }
    d.files.push(it)
  }
  const tidy = (d: PathDir<T>): PathDir<T> => {
    d.dirs = d.dirs.map((x) => {
      let y = x
      while (y.files.length === 0 && y.dirs.length === 1) {
        const only = y.dirs[0]
        y = { ...only, name: `${y.name}/${only.name}` }
      }
      return tidy(y)
    })
    d.dirs.sort((a, b) => a.name.localeCompare(b.name))
    d.files.sort((a, b) => a.path.localeCompare(b.path))
    return d
  }
  return tidy(root)
}

/** The last path segment. */
export const baseName = (path: string) =>
  path.split('/').filter(Boolean).pop() ?? path
