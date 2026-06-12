import { useState, useEffect } from 'react'
import { useAuth } from '../contexts/AuthContext'
import { api } from '../api'
import type { Session } from '../types'

export default function ProfilePage() {
  const { user, logout } = useAuth()
  const [sessions, setSessions] = useState<Session[]>([])
  const [oldPassword, setOldPassword] = useState('')
  const [newPassword, setNewPassword] = useState('')
  const [msg, setMsg] = useState('')

  useEffect(() => { api.getSessions().then(setSessions).catch(() => {}) }, [])

  const handleChangePassword = async (e: React.FormEvent) => {
    e.preventDefault()
    setMsg('')
    try {
      await api.changePassword(oldPassword, newPassword)
      setMsg('Пароль изменён')
      setOldPassword('')
      setNewPassword('')
    } catch (err: any) {
      setMsg('Ошибка: ' + (err.message || ''))
    }
  }

  const handleRevoke = async (id: string) => {
    await api.revokeSession(id)
    setSessions(sessions.filter(s => s.id !== id))
  }

  return (
    <div className="page">
      <div className="page-header">
        <h1>Профиль</h1>
        <span className="badge badge-role">{user?.role}</span>
      </div>

      <div className="card">
        <h2>Аккаунт</h2>
        <p><strong>Логин:</strong> {user?.username}</p>
        <p><strong>Email:</strong> {user?.email}</p>
        <p><strong>Группа:</strong> {user?.group_id ?? '—'}</p>
        <p><strong>Статус:</strong> {user?.is_locked ? '🔒 Заблокирован' : user?.is_active ? '✅ Активен' : '❌ Неактивен'}</p>
      </div>

      <div className="card">
        <h2>Смена пароля</h2>
        <form onSubmit={handleChangePassword}>
          <input type="password" placeholder="Старый пароль" value={oldPassword} onChange={e => setOldPassword(e.target.value)} required />
          <input type="password" placeholder="Новый пароль" value={newPassword} onChange={e => setNewPassword(e.target.value)} required />
          <button type="submit" className="btn btn-primary">Сменить</button>
        </form>
        {msg && <div className="alert alert-info">{msg}</div>}
      </div>

      <div className="card">
        <h2>Активные сессии ({sessions.length})</h2>
        <table>
          <thead>
            <tr><th>User-Agent</th><th>IP</th><th>Создана</th><th>Истекает</th><th></th></tr>
          </thead>
          <tbody>
            {sessions.map(s => (
              <tr key={s.id}>
                <td>{s.user_agent}</td>
                <td>{s.ip_address}</td>
                <td>{new Date(s.created_at).toLocaleString()}</td>
                <td>{new Date(s.expires_at).toLocaleString()}</td>
                <td><button className="btn btn-danger btn-sm" onClick={() => handleRevoke(s.id)}>Отозвать</button></td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>

      <button className="btn btn-danger" onClick={logout}>Выйти</button>
    </div>
  )
}
