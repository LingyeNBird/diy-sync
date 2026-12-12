// A sticky note window (note.html): the page inside each WebView2 window
// that internal/notewin opens on the Windows desktop.
import { StrictMode } from 'react'
import ReactDOM from 'react-dom/client'
import '@/i18n'
import '@/styles/index.css'
import { NoteApp } from './note-app'

ReactDOM.createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <NoteApp />
  </StrictMode>
)
