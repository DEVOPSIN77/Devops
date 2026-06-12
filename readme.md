# STUDENT PLATFORM — Полное руководство по платформе

## Содержание
1. [Архитектура проекта](#1-архитектура-проекта)
2. [Развёртывание инфраструктуры](#2-развёртывание-инфраструктуры)
3. [Настройка компонентов](#3-настройка-компонентов)
4. [API эндпоинты](#4-api-эндпоинты)
5. [Ролевая модель и алгоритмы действий](#5-ролевая-модель-и-алгоритмы-действий)
6. [UI Портал](#6-ui-портал-react--vite--typescript)
7. [Административная панель](#7-административная-панель)
8. [Мониторинг и алерты](#8-мониторинг-и-алерты)
9. [База данных](#9-база-данных)
10. [Безопасность](#10-безопасность)
11. [Логирование (logger_kim)](#11-логирование-logger_kim)
12. [FAQ и troubleshooting](#12-faq-и-troubleshooting)

---

## 1. Архитектура проекта

### 1.1 Общая схема

```
┌──────────────┐     ┌──────────────┐     ┌──────────────┐
│   Browser    │────▶│   Ingress    │────▶│  Auth-Service│
│ (React UI)   │     │  (nginx)     │     │  (Go/Gin)    │
└──────────────┘     └──────────────┘     └──────┬───────┘
                                                │
                    ┌───────────────────────────┼───────────────────┐
                    │                           │                   │
                    ▼                           ▼                   ▼
            ┌──────────────┐           ┌──────────────┐    ┌──────────────┐
            │  PostgreSQL  │           │    Redis     │    │  Prometheus  │
            │  (users,     │           │  (sessions,  │    │  (metrics)   │
            │   sessions,  │           │   blacklist) │    └──────┬───────┘
            │   audit_logs)│           └──────────────┘           │
            └──────────────┘                                      ▼
                                                          ┌──────────────┐
                                                          │   Grafana    │
                                                          │  (dashboards)│
                                                          └──────────────┘
```

### 1.2 Технологический стек

| Компонент | Технология | Назначение |
|-----------|-----------|------------|
| Backend | Go 1.22 + Gin | API сервер аутентификации |
| База данных | PostgreSQL 16 | Хранение пользователей, сессий, логов |
| Кэш/Сессии | Redis 7 | Хранение сессий, blacklist токенов |
| Фронтенд | React + TypeScript | UI компоненты |
| Мониторинг | Prometheus + Grafana | Сбор метрик, визуализация |
| Логирование | OpenSearch + logger_kim | Централизованное хранение логов |
| Оркестрация | Kubernetes (k3s) | Развёртывание сервисов |
| Аутентификация | JWT (HS256) + bcrypt | Защита API |

### 1.3 Структура файлов проекта

```
PROJECT7/
├── auth/                        # Go пакет аутентификации
│   ├── config.go                # Конфигурация сервиса
│   ├── errors.go                # Типы ошибок
│   ├── handlers.go              # HTTP обработчики
│   ├── metrics.go               # Prometheus метрики
│   ├── middleware.go            # JWT middleware + CORS
│   ├── models.go                # Модели данных
│   ├── seed.go                  # Инициализация БД
│   └── service.go               # Бизнес-логика
├── pkg/metrics/                 # Базовые метрики платформы
│   ├── metrics.go               # 28 метрик Prometheus
│   └── logger_integration.go    # Интеграция с logger_kim
├── Admin/                       # Административный сервис
│   ├── metrics_handler.go       # Dashboard метрик
│   ├── prometheus-values.yaml   # Helm values для мониторинга
│   └── service-monitors.yaml    # ServiceMonitor манифесты
├── frontend/src/                # React фронтенд
│   ├── components/              # UI компоненты
│   ├── hooks/                   # React хуки
│   └── types/                   # TypeScript типы
├── k8s/                         # Kubernetes манифесты
│   ├── auth-secrets.yaml        # Секреты
│   ├── auth-configmap.yaml      # Конфигурация
│   ├── postgres.yaml            # PostgreSQL StatefulSet
│   ├── redis.yaml               # Redis Deployment
│   ├── auth-deployment.yaml     # Auth сервис
│   ├── auth-ingress.yaml        # Входящий трафик
│   └── auth-alerts.yaml         # 10 alert rules
├── migrations/                  # SQL миграции
│   ├── 001_init.sql             # Схема БД
│   ├── 002_seed.sql             # Начальные данные
│   └── 003_create_admin_user.sql
├── go.mod                       # Go модуль
└── main.go                      # Точка входа
```

---

## 2. Развёртывание инфраструктуры

### 2.1 Быстрый старт (локально)

```bash
# 1. Клонировать проект
cd PROJECT7

# 2. Установить зависимости Go
go mod tidy

# 3. Запустить PostgreSQL и Redis (Docker)
docker run -d --name postgres \
  -e POSTGRES_USER=student_platform \
  -e POSTGRES_PASSWORD=postgres \
  -e POSTGRES_DB=student_platform \
  -p 5432:5432 postgres:16-alpine

docker run -d --name redis \
  -p 6379:6379 redis:7-alpine

# 4. Накатить миграции
psql -U student_platform -d student_platform -f migrations/001_init.sql

# 5. Запустить сервер
go run main.go

# Сервер запущен на http://localhost:8080
```

### 2.2 Развёртывание на Kubernetes (k3s)

```bash
# 1. Создать namespace
kubectl create namespace student-platform

# 2. Применить секреты
kubectl apply -f k8s/auth-secrets.yaml

# 3. Развернуть PostgreSQL
kubectl apply -f k8s/postgres.yaml
# Проверить: kubectl wait --for=condition=ready pod/postgres-0 -n student-platform --timeout=120s

# 4. Развернуть Redis
kubectl apply -f k8s/redis.yaml
# Проверить: kubectl wait --for=condition=ready pod -l app=redis -n student-platform --timeout=60s

# 5. Применить конфигурацию
kubectl apply -f k8s/auth-configmap.yaml

# 6. Накатить миграции
kubectl cp migrations/ postgres-0:/migrations -n student-platform
kubectl exec postgres-0 -n student-platform -- \
  psql -U student_platform -d student_platform -f /migrations/001_init.sql

# 7. Развернуть auth-сервис
kubectl apply -f k8s/auth-deployment.yaml
kubectl rollout status deployment/auth-service -n student-platform

# 8. Настроить Ingress
kubectl apply -f k8s/auth-ingress.yaml

# 9. Применить алерты
kubectl apply -f k8s/auth-alerts.yaml
```

### 2.3 Установка Prometheus + Grafana

```bash
# Установить kube-prometheus-stack
helm repo add prometheus-community https://prometheus-community.github.io/helm-charts
helm repo update
helm install kube-prom-stack prometheus-community/kube-prometheus-stack \
  -n monitoring --create-namespace \
  -f Admin/prometheus-values.yaml

# Применить ServiceMonitor
kubectl apply -f Admin/service-monitors.yaml
```

---

## 3. Настройка компонентов

### 3.1 Переменные окружения

| Переменная | Описание | Значение по умолчанию |
|-----------|---------|----------------------|
| `JWT_SECRET` | Секретный ключ для JWT | `change-me-in-production` |
| `REDIS_ADDR` | Адрес Redis | `localhost:6379` |
| `REDIS_PASSWORD` | Пароль Redis | `""` |
| `POSTGRES_HOST` | Хост PostgreSQL | `localhost` |
| `POSTGRES_USER` | Пользователь БД | `postgres` |
| `POSTGRES_PASSWORD` | Пароль БД | `postgres` |
| `POSTGRES_DB` | Имя БД | `student_platform` |
| `MAX_LOGIN_ATTEMPTS` | Макс. попыток входа | `5` |
| `LOG_LEVEL` | Уровень логирования | `info` |
| `OPENSEARCH_URL` | URL OpenSearch (для логов) | `""` |
| `OPENSEARCH_INDEX` | Индекс OpenSearch | `logs-auth` |
| `ENVIRONMENT` | Окружение | `production` |

### 3.2 UI Портал (React + Vite)

**Установка и запуск фронтенда:**

```bash
cd frontend
npm install
npm run dev    # http://localhost:3000 — прокси на :8080
```

**Сборка для production:**

```bash
npm run build  # → frontend/dist/ — serve через nginx
```

**Production-шаблон nginx:**

```nginx
server {
    listen 80;
    server_name platform.example.com;
    root /app/frontend/dist;

    location /api {
        proxy_pass http://auth-service:8080;
        proxy_set_header Authorization $http_authorization;
    }

    location / {
        try_files $uri $uri/ /index.html;
    }
}
```

### 3.3 Конфигурация (ConfigMap)

Параметры из `k8s/auth-configmap.yaml`:

```yaml
jwt:
  access_token_ttl: 900        # 15 минут (в секундах)
  refresh_token_ttl: 604800    # 7 дней (в секундах)
security:
  max_login_attempts: 5        # блокировка после 5 неудач
  lockout_duration: 900        # 15 минут блокировки
  max_active_sessions: 2       # макс. 2 активные сессии
  password_policy:
    min_length: 8
    require_numbers: true
    require_special: true
rate_limits:
  login: "5 per minute"        # 5 запросов в минуту на IP
  password_reset: "3 per hour" # 3 сброса пароля в час
  api: "100 per minute"        # 100 запросов в минуту
```

### 3.3 Генерация JWT секрета

```bash
# Linux/Mac
openssl rand -base64 48 | tr -d '\n' | tee jwt-secret.txt

# Заменить в k8s/auth-secrets.yaml
# kubectl edit secret auth-secrets -n student-platform
```

---

## 4. API эндпоинты

### 4.1 Аутентификация

| Метод | Путь | Auth | Описание |
|-------|------|------|----------|
| POST | `/api/auth/login` | Нет | Вход (username + password) |
| POST | `/api/auth/refresh` | Нет | Обновление токена |
| POST | `/api/auth/logout` | JWT | Выход (blacklist токена) |
| POST | `/api/auth/change-password` | JWT | Смена пароля |
| GET | `/api/auth/sessions` | JWT | Активные сессии |
| DELETE | `/api/auth/sessions/:id` | JWT | Отзыв сессии |

### 4.2 Администрирование (admin / super_admin)

| Метод | Путь | Role | Описание |
|-------|------|------|----------|
| GET | `/api/auth/admin/users` | admin | Список пользователей |
| POST | `/api/auth/admin/users` | admin | Создание пользователя |
| POST | `/api/auth/admin/users/:id/reset-password` | admin | Сброс пароля |
| POST | `/api/auth/admin/users/:id/lock` | admin | Блокировка аккаунта |
| POST | `/api/auth/admin/users/:id/unlock` | admin | Разблокировка |
| GET | `/api/auth/admin/groups` | admin | Список групп |
| POST | `/api/auth/admin/groups` | admin | Создание группы |
| GET | `/api/auth/admin/metrics/auth` | admin | Метрики аутентификации |
| GET | `/api/auth/super-admin/audit-logs` | super_admin | Логи аудита |

### 4.3 Проекты (student и выше)

| Метод | Путь | Auth | Описание |
|-------|------|------|----------|
| GET | `/api/projects` | JWT | Список проектов пользователя |
| POST | `/api/projects` | JWT | Создание нового проекта |
| GET | `/api/projects/:id` | JWT | Детали проекта |
| DELETE | `/api/projects/:id` | JWT | Удаление проекта |
| POST | `/api/projects/:id/start` | JWT | Запуск проекта |
| POST | `/api/projects/:id/stop` | JWT | Остановка проекта |

### 4.4 Системные

| Метод | Путь | Описание |
|-------|------|----------|
| GET | `/healthz` | Health check |
| GET | `/metrics` | Prometheus метрики (все) |
| GET | `/api/admin/metrics/dashboard` | Dashboard метрики |

### 4.5 Детальное описание эндпоинтов

#### POST `/api/auth/login` (Публичный)
Вход в систему. Rate limit: 5 запросов/мин на IP.

```bash
curl -X POST http://localhost:8080/api/auth/login \
  -H "Content-Type: application/json" \
  -d '{"username":"superadmin","password":"Admin123!@#"}'
```

**Ответ:**
```json
{
  "access_token": "eyJhbGciOiJIUzI1NiIs...",
  "refresh_token": "a1b2c3d4e5f6...",
  "expires_in": 900,
  "user": {
    "id": "uuid-here",
    "username": "superadmin",
    "email": "admin@student-platform.local",
    "role": "super_admin",
    "group_id": null,
    "is_active": true,
    "is_locked": false,
    "created_at": "2026-06-12T10:00:00Z"
  }
}
```

#### POST `/api/auth/refresh`
Обновление access token по refresh token.

```bash
curl -X POST http://localhost:8080/api/auth/refresh \
  -H "Content-Type: application/json" \
  -d '{"refresh_token":"a1b2c3d4e5f6..."}'
```

### 4.6 Защищенные эндпоинты (требуют JWT)

**Формат:** `Authorization: Bearer <access_token>`

#### POST `/api/auth/logout`
Выход из системы, инвалидация токена.

#### POST `/api/auth/change-password`
Смена пароля. Rate limit: 3 запроса/час на IP.

```bash
curl -X POST http://localhost:8080/api/auth/change-password \
  -H "Authorization: Bearer eyJhbGciOiJIUzI1NiIs..." \
  -H "Content-Type: application/json" \
  -d '{"old_password":"Admin123!@#","new_password":"NewPass123!@"}'
```

#### GET `/api/auth/sessions`
Список активных сессий пользователя.

#### DELETE `/api/auth/sessions/:session_id`
Принудительное завершение сессии.

### 4.7 Административные эндпоинты (роль admin+)

#### GET `/api/auth/admin/users`
Список всех пользователей.

```bash
curl http://localhost:8080/api/auth/admin/users \
  -H "Authorization: Bearer eyJhbGciOiJIUzI1NiIs..."
```

Параметры: `?role=student` — фильтр по роли.

#### POST `/api/auth/admin/users`
Создание нового пользователя.

```bash
curl -X POST http://localhost:8080/api/auth/admin/users \
  -H "Authorization: Bearer eyJhbGciOiJIUzI1NiIs..." \
  -H "Content-Type: application/json" \
  -d '{
    "username": "student_ivan",
    "email": "ivan@example.com",
    "role": "student",
    "group_id": 1
  }'
```

**Ответ:** пароль генерируется автоматически (12 символов) и возвращается в ответе.

#### POST `/api/auth/admin/users/:user_id/reset-password`
Сброс пароля пользователя (возвращает временный пароль).

#### POST `/api/auth/admin/users/:user_id/lock`
Блокировка пользователя на 30 минут.

#### POST `/api/auth/admin/users/:user_id/unlock`
Разблокировка пользователя.

#### GET `/api/auth/admin/groups`
Список групп.

#### POST `/api/auth/admin/groups`
Создание группы.

#### GET `/api/auth/admin/metrics/auth`
Метрики аутентификации (total_users, locked_accounts, active_sessions).

### 4.8 Эндпоинты super_admin

### 4.9 Системные эндпоинты

| Путь | Описание |
|------|---------|
| `GET /healthz` | Health check (используется в Kubernetes probes) |
| `GET /metrics` | Prometheus metrics endpoint |

---

## 5. Ролевая модель и алгоритмы действий

### 5.1 Иерархия ролей

```
super_admin (100)  ─── полный доступ ко всему
     │
     ▼
admin (80)         ─── управление группами, пользователями
     │
     ▼
teacher (60)       ─── просмотр своих групп, студентов
     │
     ▼
student (40)       ─── только свои проекты
     │
     ▼
auditor (20)       ─── только чтение логов и метрик
```

Правило: пользователь с ролью N имеет доступ ко всем endpoint'ам, требующим роль ≤ N.

### 5.2 Алгоритм действий: Регистрация студента

```
Администратор                     Система
     │                              │
     ├── POST /api/auth/admin/users ──▶ Проверка прав (admin+)
     │   {                           │
     │     username: "ivanov",       │   ├── Проверка уникальности
     │     email: "ivanov@...",      │   ├── Валидация пароля
     │     role: "student",          │   ├── bcrypt хеширование
     │     group_id: 1               │   ├── INSERT в users
     │   }                           │   └── Возврат UserDTO
     │                              │
     │◀── { username, temp_password }│
     │                              │
     ├── Передаёт студенту           │
     │   логин и временный пароль    │
     │                              │
Студент                              │
     │                              │
     ├── POST /api/auth/login ──────▶ Проверка credentials
     │   { username, password }      │   └── Возврат JWT токенов
     │                              │
     ├── POST /api/auth/change-password ──▶ Смена пароля
     │   { old_password, new_password }   └── bcrypt обновление
     │                              │
     └── Готов к работе              │
```

### 5.3 Алгоритм действий: Вход в систему

```
Пользователь                      Auth Service
     │                              │
     ├── POST /api/auth/login ──────▶
     │   { username, password }      │
     │                              ├── 1. Поиск пользователя
     │                              │    (username или email)
     │                              │
     │                              ├── 2. Проверка блокировки
     │                              │    если locked_until > now → 423 Locked
     │                              │
     │                              ├── 3. Проверка пароля
     │                              │    bcrypt.CompareHashAndPassword
     │                              │    неверно → +1 failed_attempts
     │                              │    5 ошибок → блокировка 15 мин
     │                              │
     │                              ├── 4. Проверка сессий
     │                              │    active_sessions >= 2 → 429 Too Many
     │                              │
     │                              ├── 5. Генерация JWT
     │                              │    access_token (15 мин) HS256
     │                              │    refresh_token (7 дней) hex random
     │                              │
     │                              ├── 6. Сохранение сессии
     │                              │    PostgreSQL + Redis (кэш)
     │                              │
     │                              ├── 7. update last_login
     │                              ├── 8. Сброс failed_attempts
     │                              ├── 9. Audit log: "login"
     │                              └── 10. Метрики: +login_attempts
     │                              │
     │◀── { access_token,            │
     │      refresh_token,           │
     │      expires_in,              │
     │      user }                   │
```

### 5.4 Алгоритм действий: Refresh токена

```
Клиент                            Auth Service
  │                                  │
  ├── POST /api/auth/refresh ────────▶
  │   { refresh_token }              │
  │                                  ├── Redis lookup
  │                                  │   если нет → PostgreSQL lookup
  │                                  │
  │                                  ├── Проверка revoked_at
  │                                  ├── Проверка expires_at
  │                                  │
  │                                  ├── Revoke старой сессии
  │                                  ├── Генерация новой пары токенов
  │                                  ├── Сохранение новой сессии
  │                                  └── Audit log: "token_refresh"
  │                                  │
  │◀── { access_token,               │
  │      refresh_token, ... }        │
```

### 5.5 Алгоритм действий: Блокировка аккаунта

```
Событие: 5 неудачных попыток входа за 15 минут

1. При каждой неудаче: failed_login_attempts++
2. failed_login_attempts >= max_login_attempts (5):
   → is_locked = true
   → locked_until = NOW() + 15 min
3. При попытке входа:
   → is_locked == true И locked_until > NOW():
     → 423 Account Locked
   → locked_until <= NOW():
     → разблокировка, сброс счётчика
4. Администратор может принудительно разблокировать:
   → POST /api/auth/admin/users/:id/unlock
```

### 5.6 Алгоритм действий: Сброс пароля администратором

```
Администратор                     Auth Service
     │                              │
     ├── POST /api/auth/admin/ ─────▶
     │   users/:id/reset-password    │
     │                              ├── Проверка прав (admin+)
     │                              ├── Генерация пароля (16 символов)
     │                              ├── bcrypt хеширование
     │                              ├── UPDATE password_hash
     │                              └── Audit log: "password_reset"
     │                              │
     │◀── { temp_password: "..." }   │
     │                              │
     ├── Передаёт пароль студенту    │
     └── Студент меняет пароль       │
```

---

## 6. UI Портал (React + Vite + TypeScript)

### 6.1 Структура портала

```
frontend/
├── index.html
├── package.json
├── vite.config.ts              # Прокси на Go backend :8080
├── tsconfig.json
└── src/
    ├── main.tsx                 # Точка входа
    ├── App.tsx                  # Роутинг + Layout + Guards
    ├── api.ts                   # HTTP клиент (JWT, auto-refresh, error handling)
    ├── types.ts                 # TypeScript типы (User, Session, Project, ...)
    ├── styles.css               # Тёмная тема, адаптивная сетка
    ├── contexts/
    │   └── AuthContext.tsx       # Auth state (user, login, logout, роли)
    └── components/
        ├── LoginPage.tsx        # Вход в систему
        ├── DashboardPage.tsx    # Главная: статистика, последние проекты
        ├── ProfilePage.tsx      # Профиль: смена пароля, сессии
        ├── ProjectsPage.tsx     # Управление React/Express/PostgreSQL проектами
        └── AdminPage.tsx        # Админка: пользователи, группы, аудит, метрики
```

### 6.2 Страницы и маршруты

| Путь | Страница | Доступ | Описание |
|------|----------|--------|----------|
| `/login` | LoginPage | все | Вход с username + password |
| `/` | DashboardPage | авторизованные | Статистика проектов, последние проекты |
| `/projects` | ProjectsPage | авторизованные | Создание/управление React+Express проектами |
| `/profile` | ProfilePage | авторизованные | Смена пароля, просмотр/отзыв сессий |
| `/admin` | AdminPage | admin/super_admin | Управление пользователями, группами, аудит |

### 6.3 API клиент (api.ts)

- **Автоматический refresh**: при 401 пробует `/auth/refresh`, если успешно — повторяет запрос
- **JWT в headers**: Authorization: Bearer `<token>`
- **Типизированные ответы**: все методы возвращают строго типизированные Promise

```typescript
// Пример: логин
const res = await api.login({ username: 'student01', password: '...' })
localStorage.setItem('access_token', res.access_token)

// Пример: список проектов
const projects = await api.listProjects()
// projects: Project[]
```

### 6.4 Компонент LoginPage

Форма входа с полями "Имя пользователя" и "Пароль".

**Логика работы:**
```
1. Пользователь вводит username и password
2. Отправка POST /api/auth/login
3. При успехе: сохранение access_token + refresh_token + user в localStorage
4. Автоматический redirect на dashboard
5. При ошибке: отображение сообщения (неверный пароль, блокировка и т.д.)
```

### 6.5 Компонент DashboardPage

Главная страница после входа.

**Блоки:**
- **Приветствие**: "Добро пожаловать, {username}" + роль
- **Метрики проектов**: количество проектов, запущено, остановлено, создаётся
- **Статистика платформы**: общее число пользователей, заблокированных
- **Последние проекты**: таблица до 5 последних проектов

### 6.6 Компонент ProfilePage

Личный кабинет пользователя.

**Блоки:**
- **Информация об аккаунте**: логин, email, группа, статус (активен/заблокирован)
- **Смена пароля**: старый пароль → новый пароль (мин. 8 символов)
- **Активные сессии**: таблица всех активных сессий с IP, User-Agent, датами

### 6.7 Компонент ProjectsPage

Управление проектами (React + Express + PostgreSQL).

**Функции:**
- **Создание проекта**: форма (название, описание) → POST /api/projects
- **Список проектов**: карточки с названием, статусом, датой, портом
- **Управление статусом**: кнопки "Запустить" / "Остановить" / "Удалить"
- **Информация об инфраструктуре**: PostgreSQL, Express, shared node_modules

**Статусы проекта:**
| Статус | Описание |
|--------|----------|
| `creating` | Проект создаётся, выделяется порт |
| `running` | Проект запущен, доступен по порту |
| `stopped` | Проект остановлен |
| `error` | Ошибка при создании/запуске |

### 6.8 Компонент AdminPage

Панель администратора с 4 вкладками.

**Вкладка "Пользователи":**
- Таблица всех пользователей (логин, email, роль, группа, статус)
- Создание пользователя (логин, email, пароль, роль, группа)
- Блокировка/разблокировка
- Сброс пароля (показывает временный пароль)

**Вкладка "Группы":**
- Список групп
- Создание группы

**Вкладка "Аудит":**
- Таблица всех audit-логов (время, user_id, действие, детали, IP)

**Вкладка "Метрики":**
- Карточки: всего пользователей, заблокировано, активных сессий

---

## 7. Административная панель

### 7.1 Метрики (Admin/metrics_handler.go)

Три эндпоинта для встроенной админ-панели:

#### GET `/admin/api/metrics/dashboard`
Ключевые метрики платформы одним запросом:

| Метрика | PromQL запрос |
|---------|--------------|
| Активные студенты | `sum(business_daily_active_students)` |
| По группам | `sum(business_daily_active_students) by (group_id)` |
| За месяц | `sum(business_monthly_active_students)` |
| Всего проектов | `sum(student_projects_created_total)` |
| Запущенные проекты | `sum(student_running_projects_total) by (group_id)` |
| Error rate | `sum(rate(api_http_requests_total{status_code=~"5.."}[1h])) / sum(rate(api_http_requests_total[1h]))` |
| P95 latency | `histogram_quantile(0.95, sum(rate(api_http_request_duration_seconds_bucket[5m])) by (le))` |
| Top студентов | `topk(10, sum(increase(student_actions_total[7d])) by (student_id, group_id))` |
| Диск | `topk(20, business_student_disk_usage_bytes)` |
| Буфер логгера | `logger_kim_buffer_size` |
| Потери логов | `rate(logger_kim_dropped_events_total[5m])` |

#### GET `/admin/api/metrics/range?query=...&start=...&end=...&step=15s`
Произвольный range-запрос для построения графиков.

#### GET `/admin/api/metrics/stream` (WebSocket)
Real-time обновления каждые 5 секунд:
- active_projects, active_sessions, errors_last_5m, requests_per_sec

### 7.2 Prometheus Values

Настройки из `Admin/prometheus-values.yaml`:

- Retention: 30 дней / 25GB
- Resources: Prometheus 768Mi/1.5Gi
- Scrape interval: 30s (снижение нагрузки)
- Alertmanager: Telegram через webhook
- Grafana: OpenSearch datasource, plugins
- node-exporter + kube-state-metrics — минимальные лимиты

---

## 8. Мониторинг и алерты

### 8.1 Prometheus метрики (auth-сервис)

Всего 13 метрик, зарегистрированных в `auth/metrics.go`:

| Метрика | Тип | Лейблы | Описание |
|---------|-----|--------|----------|
| `auth_login_attempts_total` | Counter | result, role | Все попытки входа |
| `auth_failed_login_total` | Counter | username, role | Неудачные попытки |
| `auth_login_duration_seconds` | Histogram | username | Время входа |
| `auth_active_sessions_total` | Gauge | role | Активные сессии |
| `auth_middleware_failures_total` | Counter | reason | Ошибки middleware |
| `auth_middleware_duration_seconds` | Histogram | role | Время проверки JWT |
| `auth_refresh_token_success_total` | Counter | role | Успешные refresh |
| `auth_refresh_token_failures_total` | Counter | reason | Ошибки refresh |
| `auth_logout_total` | Counter | role | Выходы из системы |
| `auth_total_users` | Gauge | — | Всего пользователей |
| `auth_locked_accounts_total` | Gauge | — | Заблокированных аккаунтов |
| `auth_password_changes_total` | Counter | role | Смен пароля |
| `auth_session_revocations_total` | Counter | role | Отзывов сессий |

### 8.2 Alert rules (10 правил)

**Критические (critical):**
- **BruteForceAttack** — >10 неудачных попыток входа за 5 мин (один пользователь)
- **AuthServiceDown** — сервис недоступен >1 мин
- **SuspiciousIPAccess** — >20 неудачных попыток с одного IP за 30 мин

**Предупреждения (warning):**
- **AccountLocked** — один или более аккаунтов заблокированы
- **HighLoginFailureRate** — >50% неудачных входов
- **SuspiciousSessionActivity** — множество попыток использовать expired refresh token
- **HighAuthLatency** — p95 latency >2 секунды
- **TokenRefreshFailure** — высокая частота ошибок refresh

**Информационные (info):**
- **ExcessiveSessionsPerUser** — пользователь превысил 2 активные сессии
- **ManyPasswordChanges** — >20 смен пароля за час

### 8.3 Команды для работы с алертами

```bash
# Просмотр активных алертов
kubectl get prometheusrule -n monitoring

# Просмотр статуса Alertmanager
kubectl port-forward -n monitoring svc/kube-prom-stack-alertmanager 9093:9093
# Открыть http://localhost:9093

# Просмотр метрик в Prometheus
kubectl port-forward -n monitoring svc/kube-prom-stack-prometheus 9090:9090
# Открыть http://localhost:9090

# Просмотр Grafana
kubectl port-forward -n monitoring svc/kube-prom-stack-grafana 3000:80
# Открыть http://localhost:3000 (admin / пароль из prometheus-values.yaml)
```

---

## 9. База данных

### 9.1 Схема (7 таблиц)

```
┌─────────────────────────────────────────────────────┐
│                     groups                          │
├─────────────────────────────────────────────────────┤
│ id (SERIAL PK)                                      │
│ name (VARCHAR 50, UNIQUE)                           │
│ teacher_id (UUID → users)                           │
│ max_students (INT, DEFAULT 30)                      │
│ quota_disk_gb (INT, DEFAULT 1)                      │
│ quota_max_projects (INT, DEFAULT 5)                 │
│ created_at (TIMESTAMP)                              │
└─────────────┬───────────────────────────────────────┘
              │ 1:N
┌─────────────▼───────────────────────────────────────┐
│                     users                           │
├─────────────────────────────────────────────────────┤
│ id (UUID PK, gen_random_uuid())                     │
│ username (VARCHAR 50, UNIQUE)                       │
│ email (VARCHAR 255, UNIQUE)                         │
│ password_hash (VARCHAR 255)                         │
│ role (VARCHAR 20, CHECK)                            │
│ group_id (INT → groups)                             │
│ is_active (BOOLEAN, DEFAULT true)                   │
│ is_locked (BOOLEAN, DEFAULT false)                  │
│ locked_until (TIMESTAMP)                            │
│ failed_login_attempts (INT, DEFAULT 0)              │
│ last_login_at (TIMESTAMP)                           │
│ last_login_ip (INET)                                │
│ created_at (TIMESTAMP)                              │
│ updated_at (TIMESTAMP)                              │
│ deleted_at (TIMESTAMP) — soft delete                │
└─────────────┬───────────────────────────────────────┘
              │ 1:N                     1:N
┌─────────────▼─────────────┐ ┌─────────▼─────────────┐
│        sessions           │ │    password_resets     │
├───────────────────────────┤ ├───────────────────────┤
│ id (UUID PK)              │ │ id (UUID PK)          │
│ user_id (UUID)            │ │ user_id (UUID)        │
│ access_token (VARCHAR500) │ │ token (VARCHAR,UNIQUE)│
│ refresh_token (VARCHAR)   │ │ expires_at (TIMESTAMP)│
│ user_agent (TEXT)         │ │ used_at (TIMESTAMP)   │
│ ip_address (INET)         │ │ created_at (TIMESTAMP)│
│ expires_at (TIMESTAMP)    │ └───────────────────────┘
│ created_at (TIMESTAMP)    │
│ revoked_at (TIMESTAMP)    │
└───────────────────────────┘

         ┌──────────────────────────────┐
         │         audit_logs           │
         ├──────────────────────────────┤
         │ id (BIGSERIAL PK)            │
         │ user_id (UUID)               │
         │ action (VARCHAR 100)         │
         │ details (JSONB)              │
         │ ip_address (INET)            │
         │ user_agent (TEXT)            │
         │ created_at (TIMESTAMP)       │
          └──────────────────────────────┘

         ┌─────────────────────────────────────┐
         │              projects                │
         ├──────────────────────────────────────┤
         │ id (UUID PK, gen_random_uuid())      │
         │ user_id (UUID → users)               │
         │ name (VARCHAR 128)                   │
         │ description (TEXT)                   │
         │ status (VARCHAR 20, CHECK)           │
         │ port (INTEGER)                       │
         │ created_at (TIMESTAMPTZ)             │
         │ updated_at (TIMESTAMPTZ)             │
         │ deleted_at (TIMESTAMPTZ)             │
         └──────────────────────────────────────┘

         ┌─────────────────────────────────────┐
         │          project_infra               │
         ├──────────────────────────────────────┤
         │ id (SERIAL PK)                      │
         │ name (VARCHAR 64, UNIQUE)            │
         │ value (TEXT)                        │
         │ updated_at (TIMESTAMPTZ)            │
         └──────────────────────────────────────┘
```

### 9.2 Индексы

```sql
idx_users_username ON users(username) WHERE deleted_at IS NULL
idx_users_email ON users(email) WHERE deleted_at IS NULL
idx_users_role ON users(role)
idx_sessions_user_id ON sessions(user_id)
idx_sessions_refresh_token ON sessions(refresh_token)
idx_audit_logs_user_id ON audit_logs(user_id)
idx_audit_logs_created_at ON audit_logs(created_at)
idx_password_resets_token ON password_resets(token)
idx_projects_user_id ON projects(user_id)
idx_projects_status ON projects(status)
```

### 9.3 Полезные SQL запросы

```sql
-- Активные пользователи
SELECT role, COUNT(*) FROM users WHERE deleted_at IS NULL GROUP BY role;

-- Заблокированные аккаунты
SELECT username, locked_until FROM users WHERE is_locked = true AND deleted_at IS NULL;

-- Активные сессии по пользователям
SELECT u.username, COUNT(s.id) as sessions
FROM users u LEFT JOIN sessions s ON u.id = s.user_id
WHERE s.revoked_at IS NULL AND s.expires_at > NOW()
GROUP BY u.username;

-- Audit log действий
SELECT action, COUNT(*) as count FROM audit_logs
WHERE created_at > NOW() - INTERVAL '24 hours'
GROUP BY action ORDER BY count DESC;

-- Недавние неудачные попытки входа
SELECT u.username, al.ip_address, al.created_at
FROM audit_logs al JOIN users u ON u.id = al.user_id
WHERE al.action = 'login' AND al.details->>'result' = 'failure'
ORDER BY al.created_at DESC LIMIT 20;

-- Проекты пользователя
SELECT p.name, p.status, p.port, p.created_at
FROM projects p WHERE p.user_id = 'user-id-here' AND p.deleted_at IS NULL
ORDER BY p.created_at DESC;

-- Сводка по проектам
SELECT status, COUNT(*) FROM projects WHERE deleted_at IS NULL GROUP BY status;

-- Инфраструктура
SELECT * FROM project_infra;
```

---

## 10. Безопасность

### 10.1 Механизмы защиты

| Механизм | Описание | Конфигурация |
|----------|---------|--------------|
| **bcrypt cost=12** | Хеширование паролей | ~250ms на проверку |
| **JWT HS256** | Подпись токенов | Secret в Kubernetes Secret |
| **Access TTL 15m** | Короткоживущие токены | Настраивается |
| **Refresh TTL 7d** | Долгоживущие токены | Отзываются при logout |
| **Rate limiting** | Per IP, per endpoint | login: 5/min, password: 3/h |
| **Lockout** | После N неудач | 5 попыток → 15 мин блокировки |
| **Max sessions** | Лимит активных сессий | 2 на пользователя |
| **Blacklist** | Отозванные токены в Redis | Хранятся до expiry |
| **Audit logs** | Все sensitive действия | Хранятся в PostgreSQL |
| **Soft delete** | users.deleted_at | Восстановление аккаунта |
| **Input validation** | Gin binding + password policy | min 8 chars, number, special |
| **CORS** | Контроль доступа с фронтенда | Настраивается |

### 10.2 Лучшие практики

**Для администратора:**
1. Смените пароль super_admin после первого входа
2. Регулярно проверяйте audit_logs
3. Настройте алерты в Telegram
4. Используйте разные JWT_SECRET для разных окружений
5. Ограничьте количество админов

**Для пользователей:**
1. Используйте уникальные пароли
2. Не передавайте JWT токены третьим лицам
3. Завершайте сессии после работы
4. Меняйте пароль раз в 3 месяца

### 10.3 Обработка ошибок

| HTTP код | Ошибка | Причина |
|----------|--------|---------|
| 400 | `invalid username or password` | Неверные credentials |
| 400 | `password does not meet security requirements` | Слабый пароль |
| 400 | `user with this username or email already exists` | Дубликат |
| 401 | `account is locked` | Блокировка за brute force |
| 401 | `maximum active sessions exceeded` | Превышен лимит сессий |
| 401 | `missing authorization token` | Нет токена |
| 401 | `invalid or expired token` | Токен истёк/невалидный |
| 401 | `token has been revoked` | Токен отозван (logout) |
| 403 | `insufficient permissions` | Недостаточно прав |
| 429 | `rate limit exceeded` | Превышен rate limit |

---

## 11. Логирование (logger_kim)

### 11.1 Архитектура логирования

```
┌─────────────────────────────────────────────────────────────┐
│                   Auth Service (Go)                          │
│  ┌──────────────────────────────────────────────────────┐   │
│  │ AuthService (service.go)                              │   │
│  │  ┌────────────────────────────────────────────────┐  │   │
│  │  │ logger_kim.Logger (поле s.log)                  │  │   │
│  │  │   ├── StdoutHandler (JSON в stdout)             │  │   │
│  │  │   ├── FileHandler (ротация, опционально)        │  │   │
│  │  │   └── OpenSearchHandler (batch отправка)        │  │   │
│  │  └────────────────────────────────────────────────┘  │   │
│  └──────────────────────────────────────────────────────┘   │
│                                                             │
│  События, логирующие состояние аккаунта:                     │
│  ┌──────────────────────────────────────────────────────┐   │
│  │  Событие           Уровень   Метод                   │   │
│  ├──────────────────────────────────────────────────────┤   │
│  │  login             Info      LogAccountState          │   │
│  │  logout            Info      LogAccountState          │   │
│  │  password_changed  Info      LogAccountState          │   │
│  │  password_reset    Info      LogAccountState          │   │
│  │  user_created      Info      LogAccountState          │   │
│  │  ACCOUNT LOCKED    Warn      LockUser + LogAccountState│   │
│  │  ACCOUNT UNLOCKED  Info      UnlockUser + LogAccountState│ │
│  │  ACCOUNTS SUMMARY  Info      LogAllAccountsSummary    │   │
│  │  AUTH FAILED       Warn      AuthMiddleware           │   │
│  └──────────────────────────────────────────────────────┘   │
└─────────────────────────────────────────────────────────────┘

        ┌──────────┐    ┌───────────┐    ┌──────────────┐
        │  stdout  │    │  Файл     │    │  OpenSearch  │
        │  (JSON)  │    │ (ротация) │    │  (поиск)     │
        └──────────┘    └───────────┘    └──────────────┘
```

### 11.2 Формат лога ACCOUNT STATE

Каждое событие, связанное с аккаунтом, генерирует JSON-лог со всеми полями состояния:

```json
{
  "level": "info",
  "time": "2026-06-12T12:00:00.000Z",
  "service": "auth-service",
  "msg": "ACCOUNT STATE",
  "event": "login",
  "user_id": "u-abc123",
  "username": "student01",
  "email": "student01@example.com",
  "role": "student",
  "group_id": 1,
  "is_active": true,
  "is_locked": false,
  "failed_attempts": 0,
  "last_login": "2026-06-12T11:45:00Z",
  "last_login_ip": "10.0.0.1",
  "locked_until": "n/a",
  "created_at": "2026-06-01T08:00:00Z"
}
```

### 11.3 Формат лога ACCOUNTS SUMMARY

Периодический отчёт (каждые 15 минут + при старте + при shutdown):

```json
{
  "level": "info",
  "time": "2026-06-12T12:00:00.000Z",
  "service": "auth-service",
  "msg": "ACCOUNTS SUMMARY",
  "total_users": 120,
  "active_users": 118,
  "locked_users": 2,
  "inactive_users": 0,
  "by_role": {
    "super_admin": 1,
    "admin": 2,
    "teacher": 4,
    "student": 110,
    "auditor": 3
  }
}
```

### 11.4 Типы событий и условия вызова

| Событие | Метод | Уровень | Вызывается при |
|---------|-------|---------|----------------|
| `login` | `Login()` | Info | Успешный вход пользователя |
| `logout` | `Logout()` | Info | Явный выход из системы |
| `password_changed` | `ChangePassword()` | Info | Смена пароля самим пользователем |
| `password_reset` | `ResetPassword()` | Info | Сброс пароля администратором |
| `user_created` | `CreateUser()` | Info | Создание нового пользователя |
| `locked` | `LockUser()` | Warn | Блокировка аккаунта администратором |
| `unlocked` | `UnlockUser()` | Info | Разблокировка аккаунта |
| `AUTH FAILED` | `AuthMiddleware()` | Warn | Любой отказ JWT-аутентификации |

### 11.5 Периодические отчёты

- **При старте сервиса**: однократный `ACCOUNTS SUMMARY`
- **Каждые 15 минут**: автоматический `ACCOUNTS SUMMARY`
- **При остановке (`Close()`)**: финальный `ACCOUNTS SUMMARY`

### 11.6 Конфигурация через переменные окружения

| Переменная | По умолчанию | Описание |
|-----------|-------------|----------|
| `LOG_LEVEL` | `info` | Уровень логирования (debug, info, warn, error, fatal) |
| `OPENSEARCH_URL` | (пусто) | URL OpenSearch для централизованного логирования |
| `OPENSEARCH_INDEX` | `logs-auth` | Индекс OpenSearch |
| `ENVIRONMENT` | `production` | Окружение (production, staging, development) |

### 11.7 Команды для просмотра логов

```bash
# Логи в реальном времени
kubectl logs -f deployment/auth-service -n student-platform

# Поиск по состоянию аккаунта
kubectl logs deployment/auth-service -n student-platform | grep "ACCOUNT STATE"

# Поиск только по блокировкам
kubectl logs deployment/auth-service -n student-platform | grep "ACCOUNT LOCKED"

# Поиск сводки
kubectl logs deployment/auth-service -n student-platform | grep "ACCOUNTS SUMMARY"

# Поиск отказов аутентификации
kubectl logs deployment/auth-service -n student-platform | grep "AUTH FAILED"

# Просмотр через OpenSearch (если настроен)
curl -X GET "http://opensearch:9200/logs-auth/_search?q=msg:ACCOUNT%20STATE&pretty"
```

---

## 12. FAQ и troubleshooting

### 12.1 «terminated» — что значит?

**terminated** (завершён) — это статус объекта в Kubernetes, означающий что под/Pod завершил свою работу и больше не запущен.

**Типичные причины:**
- **Completed** — Pod выполнил задачу (например, миграция БД) и успешно завершился
- **Error** — Pod упал с ошибкой и завершился аварийно
- **Evicted** — Pod вытеснен с ноды из-за нехватки ресурсов
- **OOMKilled** — Pod превысил лимит памяти (OOM — Out Of Memory)
- **CrashLoopBackOff** — Pod постоянно падает и перезапускается

**Как проверить:**
```bash
kubectl get pods -n student-platform
kubectl describe pod <pod-name> -n student-platform
kubectl logs <pod-name> -n student-platform --previous
```

**Для auth-service ожидаемый статус:** `Running` (2 реплики, всегда работают).

**Что делать если Pod в статусе `CrashLoopBackOff`:**
```bash
# Посмотреть логи
kubectl logs -f deployment/auth-service -n student-platform

# Проверить, что PostgreSQL доступен
kubectl exec -it postgres-0 -n student-platform -- pg_isready

# Проверить, что Redis доступен
kubectl exec -it deploy/redis -n student-platform -- redis-cli ping

# Проверить секреты
kubectl describe secret auth-secrets -n student-platform
```

### 12.2 Потерял пароль super_admin

```bash
# 1. Подключиться к PostgreSQL
kubectl exec -it postgres-0 -n student-platform -- psql -U student_platform

# 2. Сгенерировать новый bcrypt hash (используйте любой онлайн-инструмент или Go)
# Пример: python3 -c "import bcrypt; print(bcrypt.hashpw(b'NewPass123!@', bcrypt.gensalt(12)).decode())"

# 3. Обновить пароль
UPDATE users SET password_hash = '<new_bcrypt_hash>', updated_at = NOW() WHERE username = 'superadmin';
```

### 12.3 Redis не отвечает

Проверьте:
```bash
kubectl logs deploy/redis -n student-platform
kubectl describe pvc redis-pvc -n student-platform  # проверить, что PVC не заполнен

# Очистка всех ключей (если нужно)
kubectl exec -it deploy/redis -n student-platform -- redis-cli -a "$REDIS_PASSWORD" FLUSHALL
```

### 12.4 Все пользователи заблокированы (например, после тестов)

```bash
# Разблокировать всех
kubectl exec postgres-0 -n student-platform -- psql -U student_platform -c "
  UPDATE users SET is_locked = false, locked_until = NULL, failed_login_attempts = 0, updated_at = NOW()
  WHERE is_locked = true;
"
```

### 12.5 Быстрые команды для ежедневной работы

```bash
# Проверить статус всех подов
kubectl get pods -n student-platform -o wide

# Посмотреть логи auth-service
kubectl logs -f -l app=auth-service -n student-platform

# Пробросить порт для локальной отладки
kubectl port-forward svc/auth-service 8080:8080 -n student-platform

# Зайти в контейнер
kubectl exec -it deploy/auth-service -n student-platform -- sh

# Посмотреть метрики
curl http://localhost:8080/metrics | grep auth_

# Перезапустить auth-service
kubectl rollout restart deployment auth-service -n student-platform

# Посмотреть алерты
kubectl get prometheusrule -n monitoring auth-alert-rules -o yaml

# Просмотр размера БД
kubectl exec postgres-0 -n student-platform -- \
  psql -U student_platform -c "
  SELECT pg_database_size('student_platform')/1024/1024 as size_mb;
  "

# Подсчёт пользователей
kubectl exec postgres-0 -n student-platform -- \
  psql -U student_platform -c "
  SELECT role, COUNT(*) as count FROM users WHERE deleted_at IS NULL GROUP BY role;
  "
```

### 12.6 Команды для разработчика

```bash
# Локальный запуск с перезагрузкой при изменениях (требуется air)
# Установка: go install github.com/cosmtrek/air@latest
air

# Сборка Docker образа
docker build -t student-platform/auth-service:latest .

# Загрузка в registry (замените на ваш)
docker tag student-platform/auth-service:latest your-registry/auth-service:latest
docker push your-registry/auth-service:latest

# Обновление образа в Kubernetes
kubectl set image deployment/auth-service -n student-platform \
  auth-service=your-registry/auth-service:latest

# Прогрев кэша (выполнить логин для предзагрузки)
for i in {1..5}; do
  curl -X POST http://localhost:8080/api/auth/login \
    -H "Content-Type: application/json" \
    -d '{"username":"superadmin","password":"Admin123!@#"}'
done
```

### 12.7 PostgreSQL: резервное копирование

```bash
# Создать дамп
kubectl exec postgres-0 -n student-platform -- \
  pg_dump -U student_platform student_platform > backup_$(date +%Y%m%d).sql

# Восстановить
kubectl exec -i postgres-0 -n student-platform -- \
  psql -U student_platform student_platform < backup_20260612.sql
```

---

## Приложение: Полный алгоритм жизненного цикла сессии

```
1. РЕГИСТРАЦИЯ (admin)
   └── POST /admin/users → User с role="student"

2. ПЕРВЫЙ ВХОД (student)
   └── POST /login → access_token (15m) + refresh_token (7d)
   └── POST /change-password ← обязательная смена временного пароля

3. РАБОТА (student)
   └── Каждый запрос с access_token
   └── При истечении access_token → POST /refresh → новый access_token
   └── При истечении refresh_token (7d) → новый логин

4. НЕСКОЛЬКО УСТРОЙСТВ
   └── До 2-х активных сессий одновременно
   └── Третье устройство → ошибка "max sessions exceeded"

5. ЗАВЕРШЕНИЕ СЕССИИ
   └── Явное: POST /logout → токен в blacklist
   └── Через UI: DELETE /sessions/:id → revoked_at
   └── Автоматическое: после истечения refresh_token

6. БЛОКИРОВКА
   └── 5 неудачных попыток за 15 минут → аккаунт заблокирован
   └── Через 15 минут → автоматическая разблокировка
   └── Админ может разблокировать принудительно

7. СБРОС ПАРОЛЯ (admin)
   └── POST /admin/users/:id/reset-password
   └── Студент входит с временным паролем
   └── Обязательная смена пароля при входе
```

---

*Документация создана: 12 июня 2026*
*Версия платформы: 1.0.0*
#   D e v o p s  
 