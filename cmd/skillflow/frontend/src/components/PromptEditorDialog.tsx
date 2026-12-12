import { useEffect, useMemo, useRef, useState } from 'react'
import { Braces, FileText, Image as ImageIcon, Link2, Sparkles, Trash2, X } from 'lucide-react'
import { Field, FieldLabel } from '@ui-sdk/react/field'
import { GlassButton } from '@/components/liquid-glass'
import { GlassDialog, GlassDialogClose, GlassDialogContent, GlassDialogFooter, GlassDialogIcon, GlassDialogTitle } from '@/components/liquid-glass/glass-dialog'
import { GlassInput } from '@/components/liquid-glass/glass-input'
import { GlassSelect } from '@/components/liquid-glass/glass-select'
import { shell } from '../lib/shell'
import { useLanguage } from '../contexts/LanguageContext'
import { appendPromptImageURL, normalizePromptImageURLs, normalizePromptPreviewImageURL, parsePromptWebLinkLine, type PromptWebLink } from '../lib/promptRichContent'

export type PromptDraft = {
  originalName?: string
  name: string
  description: string
  category: string
  content: string
  imageURLs: string[]
  webLinks: PromptWebLink[]
}

type PromptEditorDialogProps = {
  open: boolean
  mode: 'create' | 'edit'
  draft: PromptDraft
  categories: string[]
  saving?: boolean
  error?: string
  onClose: () => void
  onSave: (draft: PromptDraft) => void
}

export default function PromptEditorDialog({
  open,
  mode,
  draft,
  categories,
  saving = false,
  error = '',
  onClose,
  onSave,
}: PromptEditorDialogProps) {
  const { t } = useLanguage()
  const [form, setForm] = useState<PromptDraft>(draft)
  const [imageURLInput, setImageURLInput] = useState('')
  const [imageError, setImageError] = useState('')
  const [webLinkInput, setWebLinkInput] = useState('')
  const [webLinkError, setWebLinkError] = useState('')
  const [previewImageURL, setPreviewImageURL] = useState<string | null>(null)
  const contentRef = useRef<HTMLTextAreaElement>(null)
  const argCounterRef = useRef(0)

  useEffect(() => {
    if (!open) return
    argCounterRef.current = 0
    setForm(draft)
    setImageURLInput('')
    setImageError('')
    setWebLinkInput('')
    setWebLinkError('')
    setPreviewImageURL(null)
  }, [draft, open])

  const lineCount = useMemo(() => {
    if (!form.content) return 1
    return form.content.replace(/\r\n/g, '\n').split('\n').length
  }, [form.content])
  const previewImages = useMemo(() => normalizePromptImageURLs(form.imageURLs ?? []), [form.imageURLs])

  const categoryOptions = useMemo(() => {
    const values = new Set(['Default', ...categories, form.category || 'Default'])
    return [...values]
  }, [categories, form.category])

  const addImageURL = () => {
    const normalizedURL = normalizePromptPreviewImageURL(imageURLInput)
    if (!normalizedURL) {
      setImageError(t('prompts.invalidImageError'))
      return
    }
    const nextImageURLs = appendPromptImageURL(form.imageURLs, normalizedURL)
    if (!nextImageURLs) {
      setImageError(t('prompts.tooManyImagesError'))
      return
    }
    setForm((current) => ({ ...current, imageURLs: nextImageURLs }))
    setImageURLInput('')
    setImageError('')
  }

  const addWebLink = () => {
    const nextLink = parsePromptWebLinkLine(webLinkInput)
    if (!nextLink) {
      setWebLinkError(t('prompts.invalidWebLinkError'))
      return
    }
    setForm((current) => ({ ...current, webLinks: [...current.webLinks, nextLink] }))
    setWebLinkInput('')
    setWebLinkError('')
  }

  const insertParameter = () => {
    const textarea = contentRef.current
    if (!textarea) return
    argCounterRef.current += 1
    const name = `arg_${argCounterRef.current}`
    const insertion = `{{${name}}}
`
    const start = textarea.selectionStart
    const end = textarea.selectionEnd
    const content = form.content
    const nextContent = content.slice(0, start) + insertion + content.slice(end)
    setForm((current) => ({ ...current, content: nextContent }))
    // Restore focus and place the caret at the cursor position after the inserted text.
    requestAnimationFrame(() => {
      textarea.focus()
      const caret = start + insertion.length
      textarea.setSelectionRange(caret, caret)
    })
  }

  return (
    <>
      <GlassDialog
        open={open}
        dismissible={!saving}
        onOpenChange={(next, details) => {
          if (next) return
          // The pane is fully controlled by the parent: Save keeps it open until the
          // parent finishes (success closes it, failure shows the error below).
          if (details.reason === 'close-press') {
            details.cancel()
            return
          }
          if (!saving) onClose()
        }}
      >
        <GlassDialogContent className="w-[min(51rem,calc(100%-2rem))]">
          <GlassDialogIcon>
            <FileText style={{ color: 'var(--accent-primary)' }} />
          </GlassDialogIcon>
          <GlassDialogTitle>
            {mode === 'create' ? t('prompts.editorCreateTitle') : t('prompts.editorEditTitle')}
          </GlassDialogTitle>
          <div className="min-h-0 flex-1 overflow-y-auto pr-1">
            <div className="mb-4 inline-flex items-center gap-2 rounded-full px-3 py-1 text-[11px] font-medium uppercase tracking-[0.16em]" style={{ background: 'var(--accent-glow)', color: 'var(--accent-primary)', border: '1px solid var(--border-accent)' }}>
              <Sparkles size={12} />
              {t('prompts.systemFile')}
            </div>

            <div className="mb-4 grid grid-cols-1 items-end gap-4 md:grid-cols-2">
              <Field name="prompt-name">
                <FieldLabel className="mb-2 block text-xs font-medium opacity-60">{t('prompts.editorNameLabel')}</FieldLabel>
                <GlassInput
                  size="lg"
                  value={form.name}
                  onValueChange={value => setForm(current => ({ ...current, name: value }))}
                  placeholder={t('prompts.editorNamePlaceholder')}
                  clearLabel={t('common.clear')}
                  className="w-full"
                />
              </Field>
              <GlassSelect
                label={<span className="text-xs font-medium opacity-60">{t('prompts.editorCategoryLabel')}</span>}
                className="w-full"
                value={form.category || 'Default'}
                onValueChange={value => setForm(current => ({ ...current, category: value ?? 'Default' }))}
                options={categoryOptions.map(category => ({ value: category, label: category }))}
              />
            </div>

            <div className="mb-4">
              <Field name="prompt-description">
                <FieldLabel className="mb-2 block text-xs font-medium opacity-60">{t('prompts.editorDescriptionLabel')}</FieldLabel>
                <GlassInput
                  size="lg"
                  value={form.description}
                  onValueChange={value => setForm(current => ({ ...current, description: value }))}
                  placeholder={t('prompts.editorDescriptionPlaceholder')}
                  clearLabel={t('common.clear')}
                  className="w-full"
                />
              </Field>
            </div>

            <div className="mb-4">
              <div className="mb-2 flex items-center justify-between gap-3 text-xs opacity-60">
                <span className="inline-flex items-center gap-2">
                  <ImageIcon size={13} />
                  {t('prompts.editorImageLabel')}
                </span>
                <span>{t('prompts.editorImageCount', { count: previewImages.length, max: 3 })}</span>
              </div>

              <div className="space-y-2">
                {form.imageURLs.length === 0 && (
                  <div className="rounded-2xl border border-dashed px-3 py-3 text-sm opacity-60" style={{ borderColor: 'var(--border-base)', background: 'var(--bg-base)' }}>
                    {t('prompts.editorImageEmpty')}
                  </div>
                )}
              </div>

              {previewImages.length > 0 && (
                <div className="mt-3 grid grid-cols-1 gap-3 sm:grid-cols-3">
                  {previewImages.map((imageURL, index) => (
                    <div
                      key={imageURL}
                      className="group relative overflow-hidden rounded-2xl transition-transform hover:scale-[1.01]"
                      style={{ border: '1px solid var(--border-base)', background: 'var(--bg-base)' }}
                    >
                      <button
                        type="button"
                        onClick={() => setPreviewImageURL(normalizePromptPreviewImageURL(imageURL))}
                        className="block w-full"
                        title={imageURL}
                      >
                        <img src={imageURL} alt={t('prompts.editorImagePreviewAlt')} className="h-28 w-full cursor-zoom-in object-cover" />
                      </button>
                      <button
                        type="button"
                        onClick={() => setForm((current) => ({
                          ...current,
                          imageURLs: current.imageURLs.filter((_, imageIndex) => imageIndex !== index),
                        }))}
                        className="absolute right-2 top-2 rounded-full p-1.5 opacity-0 pointer-events-none transition-all duration-150 group-hover:opacity-100 group-hover:pointer-events-auto group-focus-within:opacity-100 group-focus-within:pointer-events-auto focus:opacity-100 focus:pointer-events-auto"
                        style={{ color: 'white', background: 'rgba(15, 23, 42, 0.72)' }}
                        title={t('common.delete')}
                      >
                        <Trash2 size={12} />
                      </button>
                    </div>
                  ))}
                </div>
              )}
            </div>

            <div className="mb-4">
              <div className="mb-2 flex items-center justify-between gap-3 text-xs opacity-60">
                <span className="inline-flex items-center gap-2">
                  <Link2 size={13} />
                  {t('prompts.editorLinkLabel')}
                </span>
                <span>{t('prompts.editorLinkHint')}</span>
              </div>

              {form.webLinks.length > 0 && (
                <div className="mt-3 flex flex-wrap gap-2">
                  {form.webLinks.map((link, index) => (
                    <div
                      key={`${link.label}-${link.url}-${index}`}
                      className="inline-flex max-w-full items-center overflow-hidden rounded-full"
                      style={{ color: 'var(--accent-primary)', background: 'var(--accent-glow)', border: '1px solid var(--border-accent)' }}
                    >
                      <button
                        type="button"
                        onClick={() => { void shell.OpenURL(link.url) }}
                        className="inline-flex min-w-0 items-center gap-2 px-3 py-1.5 text-xs transition-colors"
                        title={link.url}
                      >
                        <Link2 size={12} />
                        <span className="truncate">{link.label}</span>
                      </button>
                      <button
                        type="button"
                        onClick={() => setForm((current) => ({
                          ...current,
                          webLinks: current.webLinks.filter((_, linkIndex) => linkIndex !== index),
                        }))}
                        className="border-l px-2 py-1.5 transition-colors"
                        style={{ borderColor: 'var(--border-accent)' }}
                        title={t('common.delete')}
                      >
                        <X size={12} />
                      </button>
                    </div>
                  ))}
                </div>
              )}
            </div>

            <div className="mb-2 flex items-center justify-between gap-3 text-xs opacity-60">
              <span>{t('prompts.editorContentLabel')}</span>
              <span className="inline-flex items-center gap-3">
                <span>{t('prompts.editorStats', { count: form.content.length, lines: lineCount })}</span>
                <GlassButton
                  size="sm"
                  material="tinted"
                  icon={<Braces size={12} />}
                  iconPosition="start"
                  className="bg-[var(--bg-overlay)] text-[var(--text-secondary)]"
                  title={t('prompts.editorInsertParameterHint')}
                  onClick={insertParameter}
                >
                  {t('prompts.editorInsertParameter')}
                </GlassButton>
              </span>
            </div>
            <div className="rounded-2xl p-3" style={{ background: 'var(--bg-base)', border: '1px solid var(--border-base)' }}>
              <textarea
                ref={contentRef}
                value={form.content}
                onChange={(event) => setForm(current => ({ ...current, content: event.target.value }))}
                placeholder={t('prompts.editorPlaceholder')}
                className="input-base min-h-[220px] max-h-[340px] resize-y overflow-y-auto border-0 bg-transparent p-3 font-mono text-sm leading-6"
                style={{ boxShadow: 'none' }}
              />
            </div>

            <div className="mt-4 space-y-4">
              <div>
                <div className="mb-2 flex items-center gap-2 text-xs opacity-60">
                  <ImageIcon size={13} />
                  <span>{t('prompts.editorImageLabel')}</span>
                </div>
                <div className="flex items-center gap-2">
                  <GlassInput
                    size="md"
                    value={imageURLInput}
                    onValueChange={value => {
                      setImageURLInput(value)
                      if (imageError) setImageError('')
                    }}
                    onKeyDown={(event) => {
                      if (event.key !== 'Enter') return
                      event.preventDefault()
                      addImageURL()
                    }}
                    placeholder={t('prompts.editorImagePlaceholder')}
                    clearLabel={t('common.clear')}
                    clearable={false}
                    className="min-w-0 flex-1 w-auto"
                  />
                  <GlassButton
                    size="md"
                    material="tinted"
                    className="shrink-0 bg-[var(--bg-overlay)] text-[var(--text-secondary)]"
                    onClick={addImageURL}
                    disabled={!imageURLInput.trim()}
                  >
                    {t('common.add')}
                  </GlassButton>
                </div>

                {imageError && (
                  <div className="mt-2 rounded-xl px-3 py-2 text-sm" style={{ background: 'rgba(224, 123, 123, 0.12)', color: 'var(--color-error)', border: '1px solid rgba(224, 123, 123, 0.24)' }}>
                    {imageError}
                  </div>
                )}
              </div>

              <div>
                <div className="mb-2 flex items-center gap-2 text-xs opacity-60">
                  <Link2 size={13} />
                  <span>{t('prompts.editorLinkLabel')}</span>
                </div>
                <div className="flex items-center gap-2">
                  <GlassInput
                    size="md"
                    value={webLinkInput}
                    onValueChange={value => {
                      setWebLinkInput(value)
                      if (webLinkError) setWebLinkError('')
                    }}
                    onKeyDown={(event) => {
                      if (event.key !== 'Enter') return
                      event.preventDefault()
                      addWebLink()
                    }}
                    placeholder={t('prompts.editorLinkPlaceholder')}
                    clearLabel={t('common.clear')}
                    clearable={false}
                    className="min-w-0 flex-1 w-auto"
                    inputClassName="font-mono"
                  />
                  <GlassButton
                    size="md"
                    material="tinted"
                    className="shrink-0 bg-[var(--bg-overlay)] text-[var(--text-secondary)]"
                    onClick={addWebLink}
                    disabled={!webLinkInput.trim()}
                  >
                    {t('common.add')}
                  </GlassButton>
                </div>

                {webLinkError && (
                  <div className="mt-2 rounded-xl px-3 py-2 text-sm" style={{ background: 'rgba(224, 123, 123, 0.12)', color: 'var(--color-error)', border: '1px solid rgba(224, 123, 123, 0.24)' }}>
                    {webLinkError}
                  </div>
                )}
              </div>
            </div>
          </div>

          {error && (
            <div className="rounded-xl px-3 py-2 text-sm" style={{ background: 'rgba(224, 123, 123, 0.12)', color: 'var(--color-error)', border: '1px solid rgba(224, 123, 123, 0.24)' }}>
              {error}
            </div>
          )}

          <GlassDialogFooter>
            <GlassDialogClose onClick={onClose} disabled={saving}>{t('common.cancel')}</GlassDialogClose>
            <GlassDialogClose variant="solid" onClick={() => onSave(form)} disabled={saving}>
              {saving ? t('common.saving') : mode === 'create' ? t('prompts.createAction') : t('common.save')}
            </GlassDialogClose>
          </GlassDialogFooter>
        </GlassDialogContent>
      </GlassDialog>

      <GlassDialog open={previewImageURL !== null} onOpenChange={next => { if (!next) setPreviewImageURL(null) }}>
        <GlassDialogContent className="w-[min(92vw,67.5rem)]">
          <GlassDialogTitle>{t('prompts.editorImageLabel')}</GlassDialogTitle>
          {previewImageURL && (
            <div className="flex min-h-0 flex-1 items-center justify-center overflow-hidden rounded-2xl" style={{ background: 'var(--bg-base)', border: '1px solid var(--border-base)' }}>
              <img
                src={previewImageURL}
                alt={t('prompts.editorImagePreviewAlt')}
                className="max-h-[70vh] w-full object-contain"
              />
            </div>
          )}
          <GlassDialogFooter>
            <GlassDialogClose>{t('common.close')}</GlassDialogClose>
          </GlassDialogFooter>
        </GlassDialogContent>
      </GlassDialog>
    </>
  )
}