import { useState } from 'react'
import wordmarkIcon from '../assets/branding/skillflow-wordmark-icon.png'
import { useLanguage } from '../contexts/LanguageContext'

export default function Login() {
  const { t } = useLanguage()
  const [token, setToken] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  const submit = async (event: React.FormEvent) => {
    event.preventDefault()
    setBusy(true)
    setError('')
    try {
      const response = await fetch('/api/session', {
        method: 'POST',
        credentials: 'same-origin',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ token }),
      })
      if (!response.ok) {
        setError(t('web.login.invalid'))
        return
      }
      window.location.reload()
    } catch {
      setError(t('web.login.failed'))
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="min-h-screen flex items-center justify-center" style={{ background: 'var(--bg-base)', color: 'var(--text-primary)' }}>
      <form onSubmit={submit} className="w-[min(420px,92vw)] rounded-xl p-7 shadow-xl" style={{ background: 'var(--bg-elevated)', border: '1px solid var(--border)' }}>
        <div className="flex items-center gap-3 mb-6">
          <img src={wordmarkIcon} alt="SkillFlow" className="w-10 h-10" />
          <div>
            <h1 className="text-lg font-semibold">SkillFlow</h1>
            <p className="text-xs" style={{ color: 'var(--text-muted)' }}>{t('web.login.subtitle')}</p>
          </div>
        </div>
        <label className="block text-sm mb-2" htmlFor="access-token">{t('web.login.token')}</label>
        <input
          id="access-token"
          type="password"
          value={token}
          autoFocus
          onChange={(event) => setToken(event.target.value)}
          className="w-full rounded-lg px-3 py-2 text-sm outline-none mb-2"
          style={{ background: 'var(--bg-surface)', border: '1px solid var(--border)' }}
        />
        {error && <p className="text-sm mb-3" style={{ color: 'var(--error)' }}>{error}</p>}
        <button
          type="submit"
          disabled={busy || !token}
          className="w-full py-2 rounded-lg text-sm font-medium disabled:opacity-50"
          style={{ background: 'var(--accent)', color: '#fff' }}
        >
          {busy ? t('common.loading') : t('web.login.submit')}
        </button>
        <p className="text-xs mt-4 leading-relaxed" style={{ color: 'var(--text-muted)' }}>{t('web.login.hint')}</p>
      </form>
    </div>
  )
}
