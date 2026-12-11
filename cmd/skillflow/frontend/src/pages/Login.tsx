import { useState } from 'react'
import { Field, FieldLabel } from '@ui-sdk/react/field'
import { GlassActionButton } from '@/components/liquid-glass'
import { GlassInput } from '@/components/liquid-glass/glass-input'
import wordmarkIcon from '../assets/branding/skillflow-wordmark-icon.png'
import { useLanguage } from '../contexts/LanguageContext'

export default function Login() {
  const { t } = useLanguage()
  const [token, setToken] = useState('')
  const [error, setError] = useState('')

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
      setError(t('web.login.invalid'))
      throw new Error(t('web.login.invalid'))
    }
    window.location.reload()
  }

  return (
    <div className="min-h-screen flex items-center justify-center" style={{ background: 'var(--bg-base)', color: 'var(--text-primary)' }}>
      <form onSubmit={event => event.preventDefault()} className="w-[min(420px,92vw)] rounded-xl p-7 shadow-xl" style={{ background: 'var(--bg-elevated)', border: '1px solid var(--border)' }}>
        <div className="flex items-center gap-3 mb-6">
          <img src={wordmarkIcon} alt="SkillFlow" className="w-10 h-10" />
          <div>
            <h1 className="text-lg font-semibold">SkillFlow</h1>
            <p className="text-xs" style={{ color: 'var(--text-muted)' }}>{t('web.login.subtitle')}</p>
          </div>
        </div>
        <Field name="access-token">
          <FieldLabel className="mb-2 block text-sm">{t('web.login.token')}</FieldLabel>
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
        <div className="mt-4 flex justify-center">
          <GlassActionButton
            type="submit"
            material="tinted"
            className="bg-[var(--btn-primary-bg)] text-white"
            disabled={!token}
            pendingLabel={t('common.loading')}
            onAction={submit}
          >
            {t('web.login.submit')}
          </GlassActionButton>
        </div>
        <p className="text-xs mt-4 leading-relaxed" style={{ color: 'var(--text-muted)' }}>{t('web.login.hint')}</p>
      </form>
    </div>
  )
}
