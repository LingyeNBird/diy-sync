// Asking before deleting in a note window, with the component library's
// alert dialog laid out for a window a few hundred pixels wide.
// window.confirm would open WebView2's own dialog, titled with the page's
// address and cut off by a small window.
import { useCallback, useState } from 'react'
import { useTranslation } from 'react-i18next'
import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@/components/ui/alert-dialog'
import { Button, buttonVariants } from '@/components/ui/button'

export type Confirm = (text: string, ok: string) => Promise<boolean>

type Ask = { text: string; ok: string; resolve: (yes: boolean) => void }

/**
 * confirm(question, okLabel) resolves true when the user agrees; render
 * dialog somewhere in the component.
 */
export function useConfirm() {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  // Kept after closing, so the text stays while the dialog fades out.
  const [ask, setAsk] = useState<Ask>()
  const confirm: Confirm = useCallback(
    (text, ok) =>
      new Promise<boolean>((resolve) => {
        setAsk({ text, ok, resolve })
        setOpen(true)
      }),
    []
  )
  const answer = (yes: boolean) => {
    ask?.resolve(yes)
    setOpen(false)
  }
  const dialog = (
    <AlertDialog open={open} onOpenChange={(o) => !o && answer(false)}>
      <AlertDialogContent className='gap-4 p-4'>
        <AlertDialogHeader className='text-start'>
          <AlertDialogTitle className='sr-only'>{ask?.ok}</AlertDialogTitle>
          <AlertDialogDescription className='text-sm leading-snug font-medium text-foreground'>
            {ask?.text}
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter className='flex-row justify-end'>
          <AlertDialogCancel
            className={buttonVariants({ variant: 'outline', size: 'sm' })}
          >
            {t('common.cancel')}
          </AlertDialogCancel>
          <Button size='sm' variant='destructive' onClick={() => answer(true)}>
            {ask?.ok}
          </Button>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )
  return [confirm, dialog] as const
}
