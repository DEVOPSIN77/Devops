import React, { useState, useEffect } from 'react';
import { useAuth } from '../hooks/useAuth';
import type { Session } from '../types/auth';

export const SessionManager: React.FC = () => {
  const [sessions, setSessions] = useState<Session[]>([]);
  const [error, setError] = useState('');
  const { getSessions, revokeSession } = useAuth();

  const loadSessions = async () => {
    try {
      const data = await getSessions();
      setSessions(data);
    } catch {
      setError('Failed to load sessions');
    }
  };

  useEffect(() => {
    loadSessions();
    const interval = setInterval(loadSessions, 30000);
    return () => clearInterval(interval);
  }, []);

  const handleRevoke = async (sessionId: string) => {
    if (!confirm('Завершить эту сессию?')) return;

    try {
      await revokeSession(sessionId);
      setSessions((prev) => prev.filter((s) => s.id !== sessionId));
    } catch {
      setError('Failed to revoke session');
    }
  };

  const formatDate = (dateStr: string) => {
    return new Date(dateStr).toLocaleString('ru-RU');
  };

  return (
    <div className="session-manager">
      <h2>Активные сессии</h2>

      {error && <div className="alert alert-error">{error}</div>}

      {sessions.length === 0 ? (
        <p>Нет активных сессий</p>
      ) : (
        <table className="table">
          <thead>
            <tr>
              <th>Устройство</th>
              <th>IP адрес</th>
              <th>Создана</th>
              <th>Истекает</th>
              <th>Действия</th>
            </tr>
          </thead>
          <tbody>
            {sessions.map((session) => (
              <tr key={session.id}>
                <td>{session.user_agent || 'Unknown'}</td>
                <td>{session.ip_address}</td>
                <td>{formatDate(session.created_at)}</td>
                <td>{formatDate(session.expires_at)}</td>
                <td>
                  <button
                    onClick={() => handleRevoke(session.id)}
                    className="btn btn-danger btn-sm"
                    disabled={!session.is_active}
                  >
                    Завершить
                  </button>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </div>
  );
};
