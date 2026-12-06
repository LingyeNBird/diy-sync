import { useLayoutEffect, useState } from 'react'

/** The content-box size of an element, kept current with a ResizeObserver. */
export function useSize(el: HTMLElement | null) {
  const [size, setSize] = useState({ width: 0, height: 0 })
  useLayoutEffect(() => {
    if (!el) return
    const read = () =>
      setSize({ width: el.clientWidth, height: el.clientHeight })
    read()
    const ro = new ResizeObserver(read)
    ro.observe(el)
    return () => ro.disconnect()
  }, [el])
  return size
}
