// Messages to the window around the page (internal/notewin): moving and
// resizing the borderless window, signing in again.
type WebView = { postMessage: (message: string) => void }

const webview = (window as unknown as { chrome?: { webview?: WebView } }).chrome
  ?.webview

/** True inside a note window (not in a plain browser tab). */
export const inWindow = !!webview

export function host(
  msg:
    | { t: 'drag' }
    | { t: 'resize'; edge: string }
    | { t: 'reauth' }
    | { t: 'open'; url: string }
) {
  webview?.postMessage(JSON.stringify(msg))
}
