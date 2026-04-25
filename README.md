# URL Shortener

Сервис для создания коротких ссылок по типу clck.ru

Стек: Go, PostgreSQL, Redis, JWT, Docker

## Что он умеет?

- Регистрация и аутенфикация через JWT
- Создание коротких ссылок с кастомными (а не случайными) кодами и сроком годности
- Сбор метрик
- Автоматическая миграция БД при старте

## API

| Method | Path | Auth | Description |
|--------|------|------|-------------|
| POST | `/api/v1/auth/register` | — | Зарегистрироваться |
| POST | `/api/v1/auth/login` | — | Залогиниться (возвращает JWT) |
| POST | `/api/v1/urls` | ✓ | Создать новую короткую ссылку |
| GET | `/api/v1/urls` | ✓ | Получить список ссылок для данного пользователя |
| DELETE | `/api/v1/urls/{code}` | ✓ | Удалить короткую ссылку |
| GET | `/api/v1/urls/{code}/stats` | ✓ | Метрики |
| GET | `/{code}` | — | Перейти по ссылке с кодом code |

## Как запустить?

```bash
cp .env.example .env
sudo docker compose up --build
```

## Примеры

```bash
curl -X POST http://localhost:8080/api/v1/auth/register \
  -H "Content-Type: application/json" \
  -d '{"email":"abacaba@yandex.ru","password":"password123"}'

TOKEN=$(curl -s -X POST http://localhost:8080/api/v1/auth/login \
  -H "Content-Type: application/json" \
  -d '{"email":"abacaba@yandex.ru","password":"password123"}' | jq -r '.token')

curl -X POST http://localhost:8080/api/v1/urls \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"url":"https://github.com","title":"GitHub"}'

curl -X POST http://localhost:8080/api/v1/urls \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"url":"https://go.dev","custom_code":"golang","expires_at":"2026-12-31T23:59:59Z"}'

curl http://localhost:8080/api/v1/urls \
  -H "Authorization: Bearer $TOKEN"

curl http://localhost:8080/api/v1/urls/golang/stats \
  -H "Authorization: Bearer $TOKEN"

curl -L http://localhost:8080/golang
```

## Структура проекта

```
.
├── cmd/server/        # точка входа
├── internal/
│   ├── config/        # конфиг (читает из переменных окружения)
│   ├── db/            # БД
│   ├── handler/       # обработчики http-ручек
│   ├── middleware/    # middleware для JWT
│   ├── model/         # модель данных
│   ├── repository/    # SQL запросы
│   └── service/       # бизнес логика
├── docker-compose.yml
└── Dockerfile
```
