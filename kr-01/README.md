# Order Service — текущий контроль № 1

Backend-сервис заказов на Go: создание заказов, получение одного заказа и списка, смена статуса по правилам и история изменений статусов. Данные хранятся в памяти приложения.

Условие задания — в [`TASK.md`](TASK.md).

## Стек

- Go 1.22+ (в `go.mod` закреплён toolchain `go1.23.12`, Go скачает его автоматически)
- [`chi`](https://github.com/go-chi/chi) — HTTP-роутер
- `log/slog` — структурированные JSON-логи
- [`swaggo`](https://github.com/swaggo/swag) + `http-swagger` — OpenAPI и Swagger UI
- `testing` + [`testify`](https://github.com/stretchr/testify) — модульные тесты

## Архитектура

```text
HTTP request → middleware (logging → recovery) → handler → service → repository → in-memory storage
```

| Слой | Пакет | Ответственность |
|---|---|---|
| Точка входа | `cmd/api` | сборка зависимостей, запуск HTTP-сервера |
| Модель | `internal/order` | типы `Order`, `Item`, `StatusChange`, статусы, предметные ошибки, интерфейс `Repository` |
| HTTP | `internal/handler` | маршруты, разбор запросов, JSON-ответы, сопоставление ошибок с HTTP-кодами, middleware |
| Бизнес-логика | `internal/service` | валидация, расчёт суммы, правила переходов статусов, история |
| Хранилище | `internal/repository/memory` | хранение заказов в памяти, выдача ID |
| Документация | `docs` | сгенерированная Swagger-спецификация |

Зависимости передаются через конструкторы: сервис получает `order.Repository` (интерфейс) и функцию текущего времени, обработчики — интерфейс `OrderService`.

## Запуск

```bash
go mod tidy
go run ./cmd/api
```

| Переменная окружения | По умолчанию | Назначение |
|---|---|---|
| `HTTP_ADDR` | `:8080` | адрес HTTP-сервера |

- Health check: `curl http://localhost:8080/health`
- Swagger UI: <http://localhost:8080/swagger/index.html>

## Эндпоинты

| Метод | Путь | Назначение | Успех | Ошибки |
|---|---|---|---:|---|
| GET | `/health` | проверка доступности | 200 | — |
| POST | `/api/v1/orders` | создание заказа | 201 | 400 |
| GET | `/api/v1/orders` | список заказов | 200 | — |
| GET | `/api/v1/orders/{id}` | заказ по ID | 200 | 400, 404 |
| PATCH | `/api/v1/orders/{id}/status` | смена статуса | 200 | 400, 404, 409 |
| GET | `/api/v1/orders/{id}/history` | история статусов | 200 | 400, 404 |

Любая неожиданная ошибка — 500.

### Примеры

```bash
curl -X POST http://localhost:8080/api/v1/orders \
  -d '{"items":[{"name":"Keyboard","quantity":2,"price":500000}]}'
# 201 {"id":1,"items":[...],"total_price":1000000,"status":"new","created_at":"..."}

curl -X PATCH http://localhost:8080/api/v1/orders/1/status -d '{"status":"processing"}'
# 200 {"id":1,...,"status":"processing",...}

curl http://localhost:8080/api/v1/orders/1/history
# 200 [{"status":"new","changed_at":"..."},{"status":"processing","changed_at":"..."}]
```

## Бизнес-правила

- `price` — целое число в минимальных денежных единицах (копейках); `total_price` = сумма `price × quantity`.
- Заказ валиден, если в нём есть хотя бы одна позиция, у каждой непустое `name`, `quantity > 0` и `price > 0`.
- Новый заказ получает статус `new`; первая запись истории создаётся сразу.
- Разрешённые переходы: `new → processing`, `new → cancelled`, `processing → completed`, `processing → cancelled`. `completed` и `cancelled` — конечные.
- Каждая успешная смена статуса добавляет запись в историю; история отдаётся в хронологическом порядке.

## Ошибки

Все ошибки возвращаются в едином формате, без внутренних деталей:

```json
{"error": "status transition is not allowed", "code": "INVALID_STATUS_TRANSITION"}
```

| Ситуация | HTTP | `code` |
|---|---:|---|
| Тело запроса — некорректный JSON или содержит лишние поля | 400 | `INVALID_JSON` |
| ID в пути не положительное целое | 400 | `INVALID_ID` |
| Невалидные позиции заказа | 400 | `INVALID_ORDER` |
| Неизвестный статус | 400 | `INVALID_STATUS` |
| Заказ не найден | 404 | `ORDER_NOT_FOUND` |
| Недопустимый переход статуса | 409 | `INVALID_STATUS_TRANSITION` |
| Неожиданная ошибка или паника | 500 | `INTERNAL_ERROR` |

Сервис возвращает предметные ошибки из `internal/order/errors.go`, а обработчик сопоставляет их с HTTP-кодами через `errors.Is`.

## Логирование и middleware

- **Логирование запросов**: для каждого запроса пишется JSON-строка с полями `method`, `path`, `status`, `duration`, `request_id`. `request_id` берётся из заголовка `X-Request-ID` или генерируется и возвращается клиенту в том же заголовке.
- **Recovery**: паника в обработчике перехватывается, логируется с `request_id`, клиент получает JSON 500; сервер продолжает работу.

```json
{"level":"INFO","msg":"http request","method":"POST","path":"/api/v1/orders","status":201,"duration":"185µs","request_id":"9f1c2a7e4b3d6e01"}
```

## Тесты

Table-driven тесты слоя `service` (`internal/service/order_service_test.go`) с подменой репозитория через интерфейс и управляемыми часами. Покрыты: успешное создание, заказ без позиций, пустое название, нулевые и отрицательные `quantity`/`price`, расчёт суммы, получение существующего и отсутствующего заказа, список, допустимые и недопустимые переходы, конечные статусы, неизвестный статус, добавление записей и хронологический порядок истории.

```bash
go test ./...
go test ./internal/service/... -cover   # coverage: 100.0% of statements
```

## Проверки и Swagger

```bash
make check     # gofmt, go vet, go test, go build
make swagger   # перегенерировать docs/ после изменения аннотаций
```

Для `make swagger` нужна утилита: `go install github.com/swaggo/swag/cmd/swag@v1.16.4`.

## Ограничения

- Данные хранятся в памяти и теряются при перезапуске; PostgreSQL появится на следующих этапах проекта.
- In-memory хранилище не защищено мьютексом: синхронизация горутин в рамках этого этапа курса не требуется.
