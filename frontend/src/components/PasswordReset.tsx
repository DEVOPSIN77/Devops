import React, { useState } from 'react';

interface Props {
  onSubmit: (identifier: string) => Promise<void>;
}

export const PasswordReset: React.FC<Props> = ({ onSubmit }) => {
  const [email, setEmail] = useState('');
  const [message, setMessage] = useState('');
  const [error, setError] = useState('');
  const [isLoading, setIsLoading] = useState(false);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    setMessage('');
    setIsLoading(true);

    try {
      await onSubmit(email);
      setMessage('Инструкции по сбросу пароля отправлены на email');
    } catch (err: any) {
      setError(err.message || 'Ошибка при сбросе пароля');
    } finally {
      setIsLoading(false);
    }
  };

  return (
    <div className="password-reset">
      <h2>Сброс пароля</h2>

      {message && <div className="alert alert-success">{message}</div>}
      {error && <div className="alert alert-error">{error}</div>}

      <form onSubmit={handleSubmit}>
        <div className="form-group">
          <label>Email</label>
          <input
            type="email"
            value={email}
            onChange={(e) => setEmail(e.target.value)}
            required
            placeholder="Введите ваш email"
          />
        </div>

        <button type="submit" disabled={isLoading} className="btn btn-primary btn-block">
          {isLoading ? 'Отправка...' : 'Сбросить пароль'}
        </button>
      </form>

      <div className="form-links">
        <a href="/login">Вернуться к входу</a>
      </div>
    </div>
  );
};
