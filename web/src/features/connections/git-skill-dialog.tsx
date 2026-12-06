import { useState } from 'react'
import {
  Check,
  ChevronDown,
  ChevronUp,
  Copy,
  Sparkles,
  Terminal,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from '@/components/ui/dialog'
import { copyText } from '@/features/browser/rows'
import { GIT_SKILL_EN, GIT_SKILL_ZH } from './git-skill'

/** fdsync git / gh at a glance, and the AI skill to copy (like the clipboard page's). */
export function GitSkillDialog() {
  const { t, i18n } = useTranslation()
  const [skillOpen, setSkillOpen] = useState(false)
  const [copied, setCopied] = useState<string>()
  const skill = i18n.language === 'zh-CN' ? GIT_SKILL_ZH : GIT_SKILL_EN
  const copy = (key: string, text: string, message?: string) =>
    void copyText(text).then(() => {
      setCopied(key)
      if (message) toast.success(message)
      setTimeout(() => setCopied((c) => (c === key ? undefined : c)), 1800)
    })
  const commands = [
    { cmd: 'fdsync git status', desc: t('connection.gitCliGit') },
    { cmd: 'fdsync gh pr list', desc: t('connection.gitCliGh') },
    { cmd: 'fdsync git clone URL', desc: t('connection.gitCliClone') },
    { cmd: 'fdsync repo adopt', desc: t('connection.gitCliAdopt') },
    { cmd: 'fdsync repo list', desc: t('connection.gitCliList') },
    { cmd: 'fdsync gh auth login', desc: t('connection.gitCliLogin') },
    { cmd: 'fdsync repo drop', desc: t('connection.gitCliDrop') },
    { cmd: 'fdsync repo attach URL main', desc: t('connection.gitCliAttach') },
    { cmd: 'fdsync help git', desc: t('connection.gitCliHelp') },
  ]
  return (
    <Dialog>
      <DialogTrigger asChild>
        <Button size='sm' variant='outline' className='h-7'>
          <Sparkles /> {t('connection.gitSkillButton')}
        </Button>
      </DialogTrigger>
      <DialogContent className='max-h-[85vh] overflow-y-auto sm:max-w-3xl'>
        <DialogHeader>
          <DialogTitle className='flex items-center gap-2'>
            <Terminal className='size-4 text-muted-foreground' />
            {t('connection.gitCliTitle')}
          </DialogTitle>
          <DialogDescription>{t('connection.gitCliDesc')}</DialogDescription>
        </DialogHeader>
        <div className='space-y-4'>
          <div className='grid gap-2 sm:grid-cols-2'>
            {commands.map((row) => (
              <div
                key={row.cmd}
                className='flex items-start justify-between gap-2 rounded-md border bg-muted/30 px-3 py-2'
              >
                <div className='min-w-0'>
                  <code className='block truncate font-mono text-xs font-medium'>
                    {row.cmd}
                  </code>
                  <p className='mt-0.5 text-[11px] text-muted-foreground'>
                    {row.desc}
                  </p>
                </div>
                <Button
                  size='icon'
                  variant='ghost'
                  className='size-7 shrink-0'
                  onClick={() => copy(row.cmd, row.cmd)}
                  aria-label={t('browser.menu.copy')}
                >
                  {copied === row.cmd ? (
                    <Check className='size-3.5 text-emerald-500' />
                  ) : (
                    <Copy className='size-3.5' />
                  )}
                </Button>
              </div>
            ))}
          </div>

          <div className='border-t pt-3'>
            <div className='flex flex-wrap items-center justify-between gap-2'>
              <div className='min-w-0'>
                <div className='flex items-center gap-1.5 text-sm font-medium'>
                  <Sparkles className='size-4 text-primary' />
                  <span>{t('connection.gitSkillTitle')}</span>
                </div>
                <p className='mt-0.5 text-xs text-muted-foreground'>
                  {t('connection.gitSkillDesc')}
                </p>
              </div>
              <div className='flex items-center gap-2'>
                <Button
                  size='sm'
                  variant='outline'
                  onClick={() => setSkillOpen((v) => !v)}
                >
                  {skillOpen ? <ChevronUp /> : <ChevronDown />}
                  {skillOpen
                    ? t('clipboard.skillHide')
                    : t('clipboard.skillShow')}
                </Button>
                <Button
                  size='sm'
                  onClick={() =>
                    copy('skill', skill, t('connection.gitSkillCopied'))
                  }
                >
                  {copied === 'skill' ? <Check /> : <Copy />}
                  {copied === 'skill'
                    ? t('common.copied')
                    : t('clipboard.skillCopy')}
                </Button>
              </div>
            </div>
            {skillOpen && (
              <pre className='mt-3 max-h-72 overflow-auto rounded-md border bg-muted/30 p-3 font-mono text-xs leading-relaxed whitespace-pre-wrap'>
                {skill}
              </pre>
            )}
          </div>
        </div>
      </DialogContent>
    </Dialog>
  )
}
