import { useState, useEffect } from 'react'
import { api } from '../api'
import type { Project } from '../types'
import { useAuth } from '../contexts/AuthContext'

export default function ProjectsPage() {
  const { user } = useAuth()
  const [projects, setProjects] = useState<Project[]>([])
  const [showCreate, setShowCreate] = useState(false)
  const [name, setName] = useState('')
  const [description, setDescription] = useState('')

  useEffect(() => { api.listProjects().then(setProjects) }, [])

  const handleCreate = async (e: React.FormEvent) => {
    e.preventDefault()
    const p = await api.createProject({ name, description })
    setProjects([p, ...projects])
    setShowCreate(false)
    setName('')
    setDescription('')
  }

  const handleDelete = async (id: string) => {
    if (!confirm('Удалить проект? Все данные будут потеряны.')) return
    await api.deleteProject(id)
    setProjects(projects.filter(p => p.id !== id))
  }

  const handleStart = async (id: string) => {
    const p = await api.startProject(id)
    setProjects(projects.map(x => x.id === id ? p : x))
  }

  const handleStop = async (id: string) => {
    const p = await api.stopProject(id)
    setProjects(projects.map(x => x.id === id ? p : x))
  }

  return (
    <div className="page">
      <div className="page-header">
        <h1>Мои проекты</h1>
        <button className="btn btn-primary" onClick={() => setShowCreate(!showCreate)}>
          {showCreate ? 'Отмена' : '+ Новый проект'}
        </button>
      </div>

      {showCreate && (
        <form className="card" onSubmit={handleCreate}>
          <input placeholder="Название проекта" value={name} onChange={e => setName(e.target.value)} required />
          <textarea placeholder="Описание (опционально)" value={description} onChange={e => setDescription(e.target.value)} rows={3} />
          <p className="hint">Проект будет создан с React + Express + PostgreSQL. Все node_modules — общие (shared volume).</p>
          <button type="submit" className="btn btn-success">Создать проект</button>
        </form>
      )}

      {projects.length === 0 ? (
        <div className="card empty">
          <p>У вас пока нет проектов. Создайте новый проект, чтобы начать.</p>
        </div>
      ) : (
        <div className="project-grid">
          {projects.map(p => (
            <div key={p.id} className={`card project-card status-${p.status}`}>
              <div className="project-header">
                <h3>{p.name}</h3>
                <span className={`badge badge-${p.status}`}>{p.status}</span>
              </div>
              {p.description && <p className="project-desc">{p.description}</p>}
              <div className="project-meta">
                <span>Создан: {new Date(p.created_at).toLocaleDateString()}</span>
                {p.port && <span>Порт: {p.port}</span>}
              </div>
              <div className="project-actions">
                {p.status === 'stopped' || p.status === 'error' ? (
                  <button className="btn btn-sm btn-success" onClick={() => handleStart(p.id)}>Запустить</button>
                ) : p.status === 'running' ? (
                  <button className="btn btn-sm btn-warning" onClick={() => handleStop(p.id)}>Остановить</button>
                ) : null}
                {p.status === 'stopped' && (
                  <button className="btn btn-sm btn-danger" onClick={() => handleDelete(p.id)}>Удалить</button>
                )}
              </div>
            </div>
          ))}
        </div>
      )}

      <div className="card">
        <h2>Общая инфраструктура</h2>
        <div className="infra-cards">
          <div className="infra-card">
            <h4>PostgreSQL</h4>
            <p>Общая база данных для всех проектов. Каждый проект имеет свою схему.</p>
          </div>
          <div className="infra-card">
            <h4>Express API</h4>
            <p>Общий API-шлюз для аутентификации и маршрутизации запросов.</p>
          </div>
          <div className="infra-card">
            <h4>Shared node_modules</h4>
            <p>Общая директория node_modules, доступная для всех проектов (экономия места).</p>
          </div>
        </div>
      </div>
    </div>
  )
}
