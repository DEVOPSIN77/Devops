import React, { useState, useEffect } from 'react';
import { useAdminAPI } from '../hooks/useAdminAPI';
import type { User } from '../types/auth';

export const UserManagement: React.FC = () => {
  const [users, setUsers] = useState<User[]>([]);
  const [filterRole, setFilterRole] = useState('');
  const [error, setError] = useState('');
  const [success, setSuccess] = useState('');

  const [showCreateForm, setShowCreateForm] = useState(false);
  const [newUser, setNewUser] = useState({
    username: '',
    email: '',
    role: 'student' as string,
    group_id: null as number | null,
  });

  const { listUsers, createUser, resetPassword, lockUser, unlockUser } = useAdminAPI();

  const loadUsers = async () => {
    try {
      const data = await listUsers(filterRole || undefined);
      setUsers(Array.isArray(data) ? data : []);
    } catch {
      setError('Failed to load users');
    }
  };

  useEffect(() => {
    loadUsers();
  }, [filterRole]);

  const handleCreateUser = async () => {
    setError('');
    setSuccess('');

    try {
      const result = await createUser(newUser);
      if (result.error) {
        setError(result.error);
      } else {
        setSuccess(`Пользователь ${result.username} создан`);
        setShowCreateForm(false);
        setNewUser({ username: '', email: '', role: 'student', group_id: null });
        loadUsers();
      }
    } catch {
      setError('Failed to create user');
    }
  };

  const handleResetPassword = async (userId: string) => {
    if (!confirm('Сбросить пароль пользователя?')) return;

    try {
      const result = await resetPassword(userId);
      alert(`Новый временный пароль: ${result.temp_password}\n\nСообщите пользователю этот пароль.`);
    } catch {
      setError('Failed to reset password');
    }
  };

  const handleLockToggle = async (user: User) => {
    try {
      if (user.is_locked) {
        await unlockUser(user.id);
        setSuccess(`Пользователь ${user.username} разблокирован`);
      } else {
        await lockUser(user.id);
        setSuccess(`Пользователь ${user.username} заблокирован`);
      }
      loadUsers();
    } catch {
      setError('Failed to update user status');
    }
  };

  const getRoleLabel = (role: string) => {
    const labels: Record<string, string> = {
      super_admin: 'Главный админ',
      admin: 'Администратор',
      teacher: 'Преподаватель',
      student: 'Студент',
      auditor: 'Аудитор',
    };
    return labels[role] || role;
  };

  return (
    <div className="user-management">
      <div className="user-management-header">
        <h2>Управление пользователями</h2>
        <button onClick={() => setShowCreateForm(!showCreateForm)} className="btn btn-primary">
          {showCreateForm ? 'Отмена' : 'Создать пользователя'}
        </button>
      </div>

      {error && <div className="alert alert-error">{error}</div>}
      {success && <div className="alert alert-success">{success}</div>}

      {showCreateForm && (
        <div className="card create-user-form">
          <h3>Создать пользователя</h3>
          <div className="form-row">
            <div className="form-group">
              <label>Логин</label>
              <input
                type="text"
                value={newUser.username}
                onChange={(e) => setNewUser({ ...newUser, username: e.target.value })}
                placeholder="username"
              />
            </div>
            <div className="form-group">
              <label>Email</label>
              <input
                type="email"
                value={newUser.email}
                onChange={(e) => setNewUser({ ...newUser, email: e.target.value })}
                placeholder="email@example.com"
              />
            </div>
            <div className="form-group">
              <label>Роль</label>
              <select value={newUser.role} onChange={(e) => setNewUser({ ...newUser, role: e.target.value })}>
                <option value="student">Студент</option>
                <option value="teacher">Преподаватель</option>
                <option value="admin">Администратор</option>
                <option value="auditor">Аудитор</option>
              </select>
            </div>
          </div>
          <button onClick={handleCreateUser} className="btn btn-success">
            Создать
          </button>
        </div>
      )}

      <div className="filter-bar">
        <label>Фильтр по роли:</label>
        <select value={filterRole} onChange={(e) => setFilterRole(e.target.value)}>
          <option value="">Все роли</option>
          <option value="student">Студенты</option>
          <option value="teacher">Преподаватели</option>
          <option value="admin">Администраторы</option>
          <option value="auditor">Аудиторы</option>
        </select>
      </div>

      <table className="table">
        <thead>
          <tr>
            <th>Логин</th>
            <th>Email</th>
            <th>Роль</th>
            <th>Группа</th>
            <th>Статус</th>
            <th>Действия</th>
          </tr>
        </thead>
        <tbody>
          {users.map((user) => (
            <tr key={user.id}>
              <td>{user.username}</td>
              <td>{user.email}</td>
              <td>{getRoleLabel(user.role)}</td>
              <td>{user.group_id ? `Группа #${user.group_id}` : '-'}</td>
              <td>
                {user.is_locked ? (
                  <span className="badge badge-danger">Заблокирован</span>
                ) : (
                  <span className="badge badge-success">Активен</span>
                )}
              </td>
              <td className="actions">
                <button onClick={() => handleResetPassword(user.id)} className="btn btn-warning btn-sm">
                  Сброс пароля
                </button>
                <button onClick={() => handleLockToggle(user)} className="btn btn-sm btn-danger">
                  {user.is_locked ? 'Разблокировать' : 'Заблокировать'}
                </button>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
};
