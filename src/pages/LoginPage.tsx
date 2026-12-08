import { useRef, useState, type FormEvent } from 'react'
import { ArrowRight, Eye, EyeOff, Feather, LoaderCircle, LockKeyhole, Mail, Sparkles } from 'lucide-react'
import { api } from '../lib/api'
import { errorMessage } from '../lib/format'
import { useGsapEntrance } from '../utils/animations'
import type { User } from '../types'

type LoginPageProps = {
  onAuthenticated: (user: User) => void
}

export default function LoginPage({ onAuthenticated }: LoginPageProps) {
  const screenRef = useRef<HTMLElement | null>(null)
  useGsapEntrance(screenRef, { stagger: 0.12, y: 26, duration: 0.86 })

  const [mode, setMode] = useState<'login' | 'register'>('login')
  const [showPassword, setShowPassword] = useState(false)
  const [notice, setNotice] = useState('')
  const [error, setError] = useState('')
  const [submitting, setSubmitting] = useState(false)

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const formData = new FormData(event.currentTarget)
    const email = String(formData.get('email') ?? '').trim()
    const password = String(formData.get('password') ?? '')
    const name = String(formData.get('name') ?? '').trim()

    setError('')
    setNotice('')
    if (password.length < 8) {
      setError('Kata sandi minimal 8 karakter.')
      return
    }
    if (mode === 'register' && !name) {
      setError('Nama lengkap wajib diisi.')
      return
    }

    setSubmitting(true)
    try {
      if (mode === 'register') {
        await api.register({ email, password, name })
        const user = await api.login({ email, password })
        onAuthenticated(user)
      } else {
        const user = await api.login({ email, password })
        onAuthenticated(user)
      }
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <main className="auth-screen" ref={screenRef}>
      <section className="auth-art-panel" aria-label="Tentang Ruang Publikasi">
        <div className="auth-art-orbit auth-orbit-one" />
        <div className="auth-art-orbit auth-orbit-two" />
        <div className="auth-art-top"><a className="brand auth-brand" href="#home"><span className="brand-mark"><Feather size={19} /></span><span><span className="brand-name">ruang publikasi</span><span className="brand-subtitle">STUDIO • AI</span></span></a><span className="auth-version">WORKSPACE 01</span></div>
        <div className="auth-art-copy" data-animate>
          <div className="auth-kicker"><Sparkles size={13} /> DARI IDE MENJADI PUBLIKASI</div>
          <h1>Setiap data punya<br />cerita <em>untuk dibagi.</em></h1>
          <p>Ruang kerja yang mempertemukan data, desain, dan inspirasi — agar energi Anda tinggal untuk hal yang paling penting.</p>
          <div className="auth-people"><div className="avatar-stack"><span>AY</span><span>DP</span><span>RS</span><span>+</span></div><small>Dipercaya tim kreatif & peneliti</small></div>
        </div>
        <div className="auth-art-card" aria-hidden="true">
          <div className="auth-art-card-head"><span>EDISI 2025</span><span className="art-dot" /></div>
          <div className="auth-book-art"><div className="book-sun" /><div className="book-land book-land-back" /><div className="book-land book-land-front" /><div className="book-leaf leaf-a" /><div className="book-leaf leaf-b" /><div className="book-leaf leaf-c" /><span className="book-title">Merawat<br /><i>masa depan</i></span><span className="book-caption">LAPORAN KEBERLANJUTAN</span></div>
          <div className="art-card-footer"><span>Preview sampul publikasi</span><span>01 — 12</span></div>
        </div>
        <div className="auth-art-footer"><span>© 2026 Ruang Publikasi Studio</span><span>Dibuat untuk cerita yang berarti</span></div>
      </section>

      <section className="auth-form-panel">
        <div className="auth-mobile-brand"><a className="brand" href="#home"><span className="brand-mark"><Feather size={19} /></span><span><span className="brand-name">ruang publikasi</span><span className="brand-subtitle">STUDIO • AI</span></span></a></div>
        <div className="auth-form-wrap" data-animate>
          <div className="auth-welcome"><span className="auth-welcome-icon"><Feather size={17} /></span><span>Ruang kerja kreatif Anda sudah menanti</span></div>
          <h2>{mode === 'login' ? 'Selamat datang kembali' : 'Mulai cerita baru'}</h2>
          <p className="auth-subtitle">{mode === 'login' ? 'Masuk untuk melanjutkan karya yang sedang Anda susun.' : 'Buat ruang kerja dan mulai menyusun publikasi pertama Anda.'}</p>

          <div className="auth-mode-switch" role="tablist" aria-label="Jenis autentikasi">
            <button type="button" className={mode === 'login' ? 'selected' : ''} onClick={() => { setMode('login'); setNotice(''); setError('') }}>Masuk</button>
            <button type="button" className={mode === 'register' ? 'selected' : ''} onClick={() => { setMode('register'); setNotice(''); setError('') }}>Buat akun</button>
          </div>

          <form className="auth-form" onSubmit={handleSubmit}>
            {mode === 'register' && <label><span className="field-label">Nama lengkap</span><span className="auth-input-wrap"><Feather size={15} /><input className="input-field" name="name" placeholder="Nama Anda" autoComplete="name" maxLength={150} required /></span></label>}
            <label><span className="field-label">Alamat email</span><span className="auth-input-wrap"><Mail size={15} /><input className="input-field" name="email" type="email" placeholder="nama@email.com" autoComplete="email" required /></span></label>
            <label><span className="field-label">Kata sandi</span><span className="auth-input-wrap"><LockKeyhole size={15} /><input className="input-field" name="password" type={showPassword ? 'text' : 'password'} placeholder="Minimal 8 karakter" autoComplete={mode === 'login' ? 'current-password' : 'new-password'} minLength={8} required /><button className="password-toggle" type="button" aria-label={showPassword ? 'Sembunyikan kata sandi' : 'Tampilkan kata sandi'} onClick={() => setShowPassword(!showPassword)}>{showPassword ? <EyeOff size={15} /> : <Eye size={15} />}</button></span></label>
            {mode === 'login' && <div className="auth-options"><label className="remember-label"><input type="checkbox" defaultChecked /> <span>Ingat saya</span></label><button type="button" className="text-link" onClick={() => setNotice('Hubungi admin workspace untuk bantuan pemulihan akun.')}>Lupa kata sandi?</button></div>}
            <button className="btn-primary auth-submit" type="submit" disabled={submitting}>{submitting ? <><LoaderCircle size={15} className="spin" /> Memproses…</> : <>{mode === 'login' ? 'Masuk ke ruang kerja' : 'Buat akun gratis'}<ArrowRight size={15} /></>}</button>
            {error && <div className="auth-notice" role="alert">{error}</div>}
            {notice && <div className="auth-notice" role="status">{notice}</div>}
          </form>

          <div className="auth-divider"><span>DATA AMAN</span></div>
          <p className="auth-terms">Akun, proyek, template, dan data tabel disimpan pada server publikasi. Dengan melanjutkan, Anda menyetujui <a href="#ketentuan">Ketentuan Penggunaan</a> dan <a href="#privasi">Kebijakan Privasi</a>.</p>
        </div>
        <div className="auth-help">Butuh bantuan? <a href="#bantuan">Hubungi tim kami</a></div>
      </section>
    </main>
  )
}
