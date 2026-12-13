import { useState } from 'react'
import { Field, FieldLabel } from '@ui-sdk/react/field'
import { GlassActionButton } from '@/components/liquid-glass'
import { GlassInput } from '@/components/liquid-glass/glass-input'
import wordmarkIcon from '../assets/branding/skillflow-wordmark-icon.png'
import { useLanguage } from '../contexts/LanguageContext'

export default function Login({ source = '' }: { source?: string }) {
  const { t } = useLanguage()
  const [token, setToken] = useState('')
  const [error, setError] = useState('')
  const isMaster = source === 'master' || source === ''

  // Returns the real sign-in promise: a rejection (bad token or network failure)
  // keeps the button out of its success state and shows the message below.
  const submit = async () => {
    setError('')
    let response: Response
    try {
      response = await fetch('/api/session', {
        method: 'POST',
        credentials: 'same-origin',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ token }),
      })
    } catch {
      setError(t('web.login.failed'))
      throw new Error(t('web.login.failed'))
    }
    if (!response.ok) {
      const msg = isMaster ? t('web.login.masterInvalid') : t('web.login.invalid')
      setError(msg)
      throw new Error(msg)
    }
    window.location.reload()
  }

  return (
    <div
      className="precision-canvas min-h-screen flex items-center justify-center relative"
      style={{ background: 'var(--app-shell)', color: 'var(--text-primary)' }}
    >
      <form
        onSubmit={event => event.preventDefault()}
        className="relative z-10 w-[min(420px,92vw)] rounded-2xl p-7 backdrop-blur-xl"
        style={{
          background: 'color-mix(in srgb, var(--bg-elevated) 92%, transparent)',
          border: '1px solid var(--border-base)',
          boxShadow: 'var(--shadow-dialog), var(--specular-top)',
        }}
      >
        <div
          className="absolute inset-x-6 top-0 h-px"
          style={{ background: 'linear-gradient(90deg, transparent, var(--shell-divider), transparent)' }}
        />
        <div className="flex items-center gap-3 mb-6">
          <span
            className="inline-flex h-11 w-11 shrink-0 items-center justify-center rounded-xl"
            style={{
              background: 'var(--accent-glow)',
              border: '1px solid var(--border-accent)',
              boxShadow: 'var(--glow-accent-sm), var(--specular-top)',
            }}
          >
            <img src={wordmarkIcon} alt="SkillFlow" className="w-6 h-6 select-none" draggable={false} />
          </span>
          <div>
            <h1 className="text-lg font-semibold tracking-[0.01em]">SkillFlow</h1>
            <p className="text-xs" style={{ color: 'var(--text-muted)' }}>{t('web.login.subtitle')}</p>
          </div>
        </div>
        <Field name="access-token">
          <FieldLabel className="mb-2 block text-sm font-medium">
            {isMaster ? t('web.login.masterPassword') : t('web.login.token')}
          </FieldLabel>
          <GlassInput
            type="password"
            value={token}
            autoFocus
            onValueChange={value => setToken(value)}
            clearLabel={t('common.clear')}
            className="w-full"
          />
        </Field>
        {error && <p className="text-sm mt-2" style={{ color: 'var(--color-error)' }}>{error}</p>}
        <div className="mt-5 flex justify-center">
          <GlassActionButton
            type="submit"
            material="tinted"
            className="w-full bg-[var(--btn-primary-bg)] hover:bg-[var(--btn-primary-hover)] text-white"
            disabled={!token}
            pendingLabel={t('common.loading')}
            onAction={submit}
          >
            {t('web.login.submit')}
          </GlassActionButton>
        </div>
        <p className="text-xs mt-4 leading-relaxed" style={{ color: 'var(--text-muted)' }}>
          {isMaster ? t('web.login.masterHint') : t('web.login.hint')}
        </p>
      </form>
    </div>
  )
}
