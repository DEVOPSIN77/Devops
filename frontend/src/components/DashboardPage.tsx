import { useAuth } from '../contexts/AuthContext'
import { useEffect, useState } from 'react'
import { api } from '../api'
import type { Project, AuthMetrics } from '../types'

export default function DashboardPage() {
  const { user } = useAuth()
  const [projects, setProjects] = useState<Project[]>([])
  const [metrics, setMetrics] = useState<AuthMetrics | null>(null)

  useEffect(() => {
    api.listProjects().then(setProjects).catch(() => {})
    api.getAuthMetrics().then(setMetrics).catch(() => {})
  }, [])

  const running = projects.filter(p => p.status === 'running').length
  const stopped = projects.filter(p => p.status === 'stopped').length
  const creating = projects.filter(p => p.status === 'creating').length

  return (
    <div className="page">
      <h1>Добро пожаловать, {user?.username}</h1>
      <p className="subtitle">Роль: {user?.role}</p>

      <div className="metrics-grid">
        <div className="card metric-card">
          <h3>Всего проектов</h3>
          <p className="metric-value">{projects.length}</p>
        </div>
        <div className="card metric-card metric-running">
          <h3>Запущено</h3>
          <p className="metric-value">{running}</p>
        </div>
        <div className="card metric-card metric-stopped">
          <h3>Остановлено</h3>
          <p className="metric-value">{stopped}</p>
        </div>
        <div className="card metric-card metric-creating">
          <h3>Создаётся</h3>
          <p className="metric-value">{creating}</p>
        </div>
      </div>

      {metrics && (
        <div className="card">
          <h2>Статистика платформы</h2>
          <div className="stats-row">
            <span>👥 Пользователей: <strong>{metrics.total_users}</strong></span>
            <span>🔒 Заблокировано: <strong>{metrics.locked_accounts}</strong></span>
          </div>
        </div>
      )}

      {projects.length > 0 && (
        <div className="card">
          <h2>Последние проекты</h2>
          <table>
            <thead>
              <tr><th>Название</th><th>Статус</th><th>Создан</th></tr>
            </thead>
            <tbody>
              {projects.slice(0, 5).map(p => (
                <tr key={p.id}>
                  <td>{p.name}</td>
                  <td><span className={`badge badge-${p.status}`}>{p.status}</span></td>
                  <td>{new Date(p.created_at).toLocaleDateString()}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </div>
  )
}
