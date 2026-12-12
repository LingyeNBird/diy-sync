import {
  Activity,
  BookOpen,
  Columns2,
  FolderSync,
  GitCompareArrows,
  Images,
  LayoutDashboard,
  MonitorSmartphone,
  Settings,
  StickyNote,
  Trash2,
  ShieldCheck,
} from 'lucide-react'
import { type SidebarData } from '../types'

// Titles are i18n keys; AppSidebar and the command menu translate them.
export const sidebarData: SidebarData = {
  navGroups: [
    {
      title: 'nav.overview',
      items: [
        { title: 'nav.dashboard', url: '/', icon: LayoutDashboard },
        { title: 'nav.conflicts', url: '/conflicts', icon: GitCompareArrows },
        { title: 'nav.activity', url: '/activity', icon: Activity },
      ],
    },
    {
      title: 'nav.sync',
      items: [
        { title: 'nav.folders', url: '/folders', icon: FolderSync },
        {
          title: 'nav.connections',
          url: '/connections',
          icon: MonitorSmartphone,
        },
        { title: 'nav.browser', url: '/browse', icon: Columns2 },
        { title: 'nav.clipboard', url: '/clipboard', icon: Images },
        { title: 'nav.notes', url: '/notes', icon: StickyNote },
        { title: 'nav.trash', url: '/trash', icon: Trash2 },
        { title: 'nav.pairing', url: '/pair', icon: ShieldCheck },
      ],
    },
    {
      title: 'nav.server',
      items: [{ title: 'nav.settings', url: '/settings', icon: Settings }],
    },
    {
      title: 'nav.help',
      items: [{ title: 'nav.docs', url: '/docs', icon: BookOpen }],
    },
  ],
}
