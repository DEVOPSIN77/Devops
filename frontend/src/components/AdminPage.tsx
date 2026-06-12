import { useState, useEffect } from 'react'
import { api } from '../api'
import type { User, Group, AuditLog, AuthMetrics } from '../types'

export default function AdminPage() {
  const [tab, setTab] = useState<'users' | 'groups' | 'audit' | 'metrics'>('users')
  const [users, setUsers] = useState<User[]>([])
  const [groups, setGroups] = useState<Group[]>([])
  const [logs, setLogs] = useState<AuditLog[]>([])
  const [metrics, setMetrics] = useState<AuthMetrics | null>(null)

  useEffect(() => {
    if (tab === 'users') api.listUsers().then(setUsers)
    if (tab === 'groups') api.listGroups().then(setGroups)
    if (tab === 'audit') api.getAuditLogs().then(setLogs)
    if (tab === 'metrics') api.getAuthMetrics().then(setMetrics)
  }, [tab])

  return (
    <div className="page">
      <h1>Администрирование</h1>
      <nav className="tabs">
        <button className={`tab ${tab === 'users' ? 'active' : ''}`} onClick={() => setTab('users')}>Пользователи</button>
        <button className={`tab ${tab === 'groups' ? 'active' : ''}`} onClick={() => setTab('groups')}>Группы</button>
        <button className={`tab ${tab === 'audit' ? 'active' : ''}`} onClick={() => setTab('audit')}>Аудит</button>
        <button className={`tab ${tab === 'metrics' ? 'active' : ''}`} onClick={() => setTab('metrics')}>Метрики</button>
      </nav>

      {tab === 'users' && <UserTab users={users} onUpdate={() => api.listUsers().then(setUsers)} />}
      {tab === 'groups' && <GroupsTab groups={groups} onUpdate={() => api.listGroups().then(setGroups)} />}
      {tab === 'audit' && <AuditTab logs={logs} />}
      {tab === 'metrics' && <MetricsTab metrics={metrics} />}
    </div>
  )
}

function UserTab({ users, onUpdate }: { users: User[]; onUpdate: () => void }) {
  const [showCreate, setShowCreate] = useState(false)
  const [form, setForm] = useState({ username: '', email: '', password: '', role: 'student', group_id: '' })

  const handleCreate = async (e: React.FormEvent) => {
    e.preventDefault()
    await api.createUser({ ...form, group_id: form.group_id ? Number(form.group_id) : undefined })
    setShowCreate(false)
    setForm({ username: '', email: '', password: '', role: 'student', group_id: '' })
    onUpdate()
  }

  const handleLock = async (id: string) => { await api.lockUser(id); onUpdate() }
  const handleUnlock = async (id: string) => { await api.unlockUser(id); onUpdate() }
  const handleReset = async (id: string) => {
    const res = await api.resetPassword(id)
    alert(`Временный пароль: ${res.temp_password}`)
  }

  return (
    <div>
      <button className="btn btn-primary" onClick={() => setShowCreate(!showCreate)}>
        {showCreate ? 'Отмена' : '+ Создать пользователя'}
      </button>

      {showCreate && (
        <form className="card" onSubmit={handleCreate}>
          <input placeholder="Логин" value={form.username} onChange={e => setForm({ ...form, username: e.target.value })} required />
          <input placeholder="Email" type="email" value={form.email} onChange={e => setForm({ ...form, email: e.target.value })} required />
          <input placeholder="Пароль (опционально)" type="password" value={form.password} onChange={e => setForm({ ...form, password: e.target.value })} />
          <select value={form.role} onChange={e => setForm({ ...form, role: e.target.value })}>
            <option value="student">Student</option>
            <option value="teacher">Teacher</option>
            <option value="admin">Admin</option>
            <option value="auditor">Auditor</option>
          </select>
          <input placeholder="ID группы" type="number" value={form.group_id} onChange={e => setForm({ ...form, group_id: e.target.value })} />
          <button type="submit" className="btn btn-success">Создать</button>
        </form>
      )}

      <table>
        <thead>
          <tr><th>Логин</th><th>Email</th><th>Роль</th><th>Группа</th><th>Статус</th><th>Действия</th></tr>
        </thead>
        <tbody>
          {users.map(u => (
            <tr key={u.id}>
              <td>{u.username}</td>
              <td>{u.email}</td>
              <td><span className="badge badge-role">{u.role}</span></td>
              <td>{u.group_id ?? '—'}</td>
              <td>{u.is_locked ? '🔒' : u.is_active ? '✅' : '❌'}</td>
              <td className="actions">
                {u.is_locked
                  ? <button className="btn btn-sm btn-success" onClick={() => handleUnlock(u.id)}>Разблокировать</button>
                  : <button className="btn btn-sm btn-warning" onClick={() => handleLock(u.id)}>Заблокировать</button>
                }
                <button className="btn btn-sm btn-danger" onClick={() => handleReset(u.id)}>Сброс пароля</button>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}

function GroupsTab({ groups, onUpdate }: { groups: Group[]; onUpdate: () => void }) {
  const [name, setName] = useState('')

  const handleCreate = async (e: React.FormEvent) => {
    e.preventDefault()
    await api.createGroup(name)
    setName('')
    onUpdate()
  }

  return (
    <div>
      <form className="card row" onSubmit={handleCreate}>
        <input placeholder="Название группы" value={name} onChange={e => setName(e.target.value)} required />
        <button type="submit" className="btn btn-primary">Создать</button>
      </form>
      <table>
        <thead>
          <tr><th>Название</th><th>Макс. студентов</th><th>Диск (GB)</th><th>Макс. проектов</th></tr>
        </thead>
        <tbody>
          {groups.map(g => (
            <tr key={g.id}>
              <td>{g.name}</td>
              <td>{g.max_students}</td>
              <td>{g.quota_disk_gb}</td>
              <td>{g.quota_max_projects}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}

function AuditTab({ logs }: { logs: AuditLog[] }) {
  return (
    <table>
      <thead>
        <tr><th>Время</th><th>User ID</th><th>Действие</th><th>Детали</th><th>IP</th></tr>
      </thead>
      <tbody>
        {logs.map(l => (
          <tr key={l.id}>
            <td>{new Date(l.created_at).toLocaleString()}</td>
            <td>{l.user_id ?? '—'}</td>
            <td>{l.action}</td>
            <td><pre>{JSON.stringify(l.details, null, 2)}</pre></td>
            <td>{l.ip_address}</td>
          </tr>
        ))}
      </tbody>
    </table>
  )
}

function MetricsTab({ metrics }: { metrics: AuthMetrics | null }) {
  if (!metrics) return <p>Загрузка...</p>
  return (
    <div className="metrics-grid">
      <div className="card metric-card"><h3>Всего пользователей</h3><p className="metric-value">{metrics.total_users}</p></div>
      <div className="card metric-card"><h3>Заблокировано</h3><p className="metric-value">{metrics.locked_accounts}</p></div>
      <div className="card metric-card"><h3>Активных сессий</h3><p className="metric-value">
        {typeof metrics.active_sessions === 'number'
          ? metrics.active_sessions
          : Object.values(metrics.active_sessions as Record<string, number>).reduce((a, b) => a + b, 0)
        }
      </p></div>
    </div>
  )
}
