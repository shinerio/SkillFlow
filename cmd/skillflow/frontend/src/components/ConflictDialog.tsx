import { useEffect, useRef } from 'react'
import { Checkbox } from '@/components/liquid-glass/controls/Checkbox'
import { GlassDialog, GlassDialogClose, GlassDialogContent, GlassDialogDescription, GlassDialogFooter, GlassDialogTitle } from '@/components/liquid-glass/glass-dialog'
import { useLanguage } from '../contexts/LanguageContext'

interface Props<T> {
  conflicts: T[]
  onOverwrite: (conflict: T) => void
  onSkip: (conflict: T) => void
  onDone: () => void
  onCancel?: () => void
  labelForConflict?: (conflict: T) => string
  applyToRemainingLabel?: string
  applyToRemainingChecked?: boolean
  onApplyToRemainingChange?: (checked: boolean) => void
}

export default function ConflictDialog<T>({
  conflicts,
  onOverwrite,
  onSkip,
  onDone,
  onCancel,
  labelForConflict,
  applyToRemainingLabel,
  applyToRemainingChecked = false,
  onApplyToRemainingChange,
}: Props<T>) {
  const { t } = useLanguage()
  const hadConflictsRef = useRef(conflicts.length > 0)

  useEffect(() => {
    const hasConflicts = conflicts.length > 0
    const hadConflicts = hadConflictsRef.current
    if (hadConflicts && !hasConflicts) {
      onDone()
    }
    hadConflictsRef.current = hasConflicts
  }, [conflicts.length, onDone])

  if (conflicts.length === 0) {
    return null
  }

  const current = conflicts[0]
  const label = labelForConflict ? labelForConflict(current) : String(current)

  return (
    <GlassDialog
      open
      onOpenChange={(open, details) => {
        if (open) return
        // Skip / Overwrite advance to the next conflict: the pane stays up while
        // conflicts remain (the parent unmounts it after the last one).
        if (details.reason === 'close-press' && details.returnValue !== 'cancel') {
          details.cancel()
          return
        }
        onCancel?.()
      }}
    >
      <GlassDialogContent>
        <GlassDialogTitle>{t('conflictDialog.title')}</GlassDialogTitle>
        <GlassDialogDescription>
          <span className="font-medium">{label}</span> {t('conflictDialog.existsSuffix')}
        </GlassDialogDescription>
        {applyToRemainingLabel && onApplyToRemainingChange && (
          <Checkbox
            label={applyToRemainingLabel}
            size="sm"
            checked={applyToRemainingChecked}
            onChange={onApplyToRemainingChange}
          />
        )}
        <GlassDialogFooter>
          {onCancel && (
            <GlassDialogClose value="cancel" onClick={onCancel}>{t('common.cancel')}</GlassDialogClose>
          )}
          <GlassDialogClose onClick={() => onSkip(current)}>{t('conflictDialog.skip')}</GlassDialogClose>
          <GlassDialogClose variant="solid" onClick={() => onOverwrite(current)}>{t('conflictDialog.overwrite')}</GlassDialogClose>
        </GlassDialogFooter>
      </GlassDialogContent>
    </GlassDialog>
  )
}