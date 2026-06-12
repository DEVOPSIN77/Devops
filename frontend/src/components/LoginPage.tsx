import { useState, type FormEvent } from 'react'
import { useAuth } from '../contexts/AuthContext'

export default function LoginPage() {
  const { login } = useAuth()
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [error, setError] = useState('')

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault()
    setError('')
    try {
      await login({ username, password })
      window.location.href = '/'
    } catch (err: any) {
      setError(err.message || 'Login failed')
    }
  }

  return (
    <div className="page-center">
      <form className="card form-card" onSubmit={handleSubmit}>
        <h1>Student Platform</h1>
        <p className="subtitle">Вход в систему</p>
        {error && <div className="alert alert-error">{error}</div>}
        <input
          placeholder="Имя пользователя"
          value={username}
          onChange={e => setUsername(e.target.value)}
          required
        />
        <input
          type="password"
          placeholder="Пароль"
          value={password}
          onChange={e => setPassword(e.target.value)}
          required
        />
        <button type="submit" className="btn btn-primary">Войти</button>
      </form>
    </div>
  )
}
