import { useEffect, useMemo, useRef, useState } from 'react'
import { Brackets } from 'lucide-react'
import { GlassDialog, GlassDialogClose, GlassDialogContent, GlassDialogFooter, GlassDialogIcon, GlassDialogTitle } from '@/components/liquid-glass/glass-dialog'
import { GlassInput } from '@/components/liquid-glass/glass-input'
import { useLanguage } from '../contexts/LanguageContext'
import type { PromptParameter } from '../lib/promptParameters'

type PromptParametersDialogProps = {
  open: boolean
  parameters: PromptParameter[]
  onClose: () => void
  onConfirm: (values: Record<string, string>) => void
}

export default function PromptParametersDialog({
  open,
  parameters,
  onClose,
  onConfirm,
}: PromptParametersDialogProps) {
  const { t } = useLanguage()
  const [values, setValues] = useState<Record<string, string>>({})
  const [touched, setTouched] = useState<Record<string, boolean>>({})
  const [showError, setShowError] = useState(false)
  const listRef = useRef<HTMLDivElement>(null)

  useEffect(() => {
    if (!open) return
    setValues({})
    setTouched({})
    setShowError(false)
  }, [open, parameters])

  const missing = useMemo(
    () => parameters.filter((param) => !(values[param.name] ?? '').trim()),
    [parameters, values],
  )

  const handleConfirm = () => {
    setTouched((current) => {
      const next = { ...current }
      for (const param of parameters) next[param.name] = true
      return next
    })
    if (missing.length > 0) {
      setShowError(true)
      listRef.current?.querySelector('input')?.focus()
      return
    }
    const completed: Record<string, string> = {}
    for (const param of parameters) completed[param.name] = values[param.name].trim()
    onConfirm(completed)
  }

  return (
    <GlassDialog
      open={open}
      onOpenChange={(next) => {
        if (!next) onClose()
      }}
    >
      <GlassDialogContent className="w-[min(28rem,calc(100%-2rem))]">
        <GlassDialogIcon>
          <Brackets style={{ color: 'var(--accent-primary)' }} />
        </GlassDialogIcon>
        <GlassDialogTitle>{t('prompts.parameterDialogTitle')}</GlassDialogTitle>

        <div ref={listRef} className="min-h-0 flex-1 space-y-3 overflow-y-auto pr-1">
          {parameters.map((param) => {
            const invalid = touched[param.name] && !(values[param.name] ?? '').trim()
            return (
              <div key={param.name} className="flex items-center gap-3">
                <span
                  className="shrink-0 rounded px-1.5 py-0.5 font-mono text-xs"
                  style={{ color: 'var(--accent-primary)', background: 'var(--accent-glow)', border: '1px solid var(--border-accent)' }}
                >
                  {param.name}:
                </span>
                <GlassInput
                  size="md"
                  value={values[param.name] ?? ''}
                  onValueChange={(value) => {
                    setValues((current) => ({ ...current, [param.name]: value }))
                    if (value.trim()) setShowError(false)
                  }}
                  onKeyDown={(event) => {
                    if (event.key !== 'Enter') return
                    event.preventDefault()
                    handleConfirm()
                  }}
                  clearLabel={t('common.clear')}
                  clearable={false}
                  className={`min-w-0 flex-1 ${invalid ? 'ring-1 ring-[var(--color-error)]' : ''}`}
                  inputClassName={`font-mono ${invalid ? 'text-[var(--color-error)]' : ''}`}
                />
              </div>
            )
          })}

          {showError && missing.length > 0 && (
            <div className="rounded-xl px-3 py-2 text-sm" style={{ background: 'rgba(224, 123, 123, 0.12)', color: 'var(--color-error)', border: '1px solid rgba(224, 123, 123, 0.24)' }}>
              {t('prompts.parameterDialogEmptyError')}
            </div>
          )}
        </div>

        <GlassDialogFooter>
          <GlassDialogClose onClick={onClose}>{t('common.cancel')}</GlassDialogClose>
          <GlassDialogClose variant="solid" onClick={handleConfirm}>
            {t('prompts.parameterDialogConfirm')}
          </GlassDialogClose>
        </GlassDialogFooter>
      </GlassDialogContent>
    </GlassDialog>
  )
}
