# Order Service

Backend интернет-магазина на Go: каталог товаров, корзина и заказы. Снаружи это HTTP REST API с JWT, внутри три gRPC-сервиса, у каждого своя база PostgreSQL.

```text
                      ┌──gRPC──> catalog ──> db "catalog"
client ──HTTP──> gateway ──gRPC──> cart ───> db "cart"
                      └──gRPC──> orders ──> db "orders"

cart ──gRPC──> catalog   (цены)
cart ──gRPC──> orders    (создание заказа из корзины)
```

## Запуск

Нужны Docker с Compose.

```bash
cp .env.example .env      # задайте POSTGRES_PASSWORD, JWT_SECRET, AUTH_PASSWORD
docker compose up -d --build
curl http://localhost:8080/health
```

Наружу опубликован только gateway. Миграции применяет каждый сервис при старте. Swagger UI: <http://localhost:8080/swagger/index.html>.
Остановить: `docker compose down` (данные остаются), `docker compose down -v` (удаляет и данные).

`./demo.sh` проходит весь сценарий по шагам (нужны `curl` и `jq`).

## Почему такое деление на сервисы

| Сервис | Владеет | Почему отдельно |
|---|---|---|
| `catalog` | товары и цены | читается намного чаще, чем меняется; масштабируется и кэшируется независимо |
| `cart` | корзины | частые изменения короткоживущих данных; его отказ не мешает смотреть каталог и заказы |
| `orders` | заказы, статусы, история | деньги и строгие инварианты; меняется реже всего и требует транзакций |
| `gateway` | ничего | один внешний вход: HTTP, JWT, перевод ошибок; внутренние сервисы закрыты |

Границы проходят по владельцу данных: сервис читает только свою базу, чужие данные получает по gRPC. Заказ хранит копию названия и цены, поэтому изменения каталога не переписывают прошлые заказы.

Цена решения: нет общей транзакции и внешних ключей между сервисами, появляются сетевые отказы. Для такого объёма монолит был бы проще; деление сделано по требованиям проекта и по границам, где оно понадобилось бы первым.

### Согласованность при оформлении заказа

1. `cart` блокирует строку корзины (`SELECT ... FOR UPDATE`).
2. Берёт цены из `catalog`, создаёт заказ в `orders` с ключом идемпотентности корзины.
3. Удаляет корзину и фиксирует транзакцию.

Если шаг 3 не удался, ключ не меняется, и повторный checkout получает тот же заказ. Любое изменение корзины даёт новый ключ.

## API

| Метод | Путь | Назначение | Успех | Ошибки |
|---|---|---|---:|---|
| GET | `/health` | gateway и три сервиса | 200 | 503 |
| POST | `/api/v1/auth/token` | получить токен | 200 | 400, 401 |
| POST | `/api/v1/products` | добавить товар | 201 | 400 |
| GET | `/api/v1/products`, `/{id}` | товары | 200 | 400, 404 |
| GET | `/api/v1/cart` | корзина | 200 | |
| PUT | `/api/v1/cart/items/{id}` | положить товар, задать количество | 200 | 400, 404 |
| DELETE | `/api/v1/cart/items/{id}` | убрать товар | 200 | 400 |
| POST | `/api/v1/cart/checkout` | заказ из корзины | 201 | 409 |
| POST | `/api/v1/orders` | создать заказ | 201 | 400 |
| GET | `/api/v1/orders`, `/{id}` | заказы | 200 | 400, 404 |
| PATCH | `/api/v1/orders/{id}/status` | сменить статус | 200 | 400, 404, 409 |
| GET | `/api/v1/orders/{id}/history` | история статусов | 200 | 400, 404 |

Всё под `/api/v1`, кроме выдачи токена, требует `Authorization: Bearer <token>` (иначе 401). Если сервис за gateway не отвечает, ответ 503. Формат ошибки один: `{"error": "...", "code": "..."}`.

## Переменные окружения

| Переменная | Кто читает | По умолчанию |
|---|---|---|
| `JWT_SECRET` (от 32 символов), `AUTH_LOGIN`, `AUTH_PASSWORD` | gateway | обязательны |
| `JWT_TTL`, `HTTP_ADDR` | gateway | `1h`, `:8080` |
| `ORDERS_ADDR`, `CATALOG_ADDR`, `CART_ADDR` | gateway | обязательны |
| `DATABASE_URL` | orders, catalog, cart | обязательна |
| `GRPC_ADDR` | orders, catalog, cart | `:9090` |
| `CATALOG_ADDR`, `ORDERS_ADDR` | cart | обязательны |
| `POSTGRES_PASSWORD` | Compose | обязательна |

Compose задаёт адреса и `DATABASE_URL` сам; в `.env` нужны только секреты.

## Структура

| Путь | Ответственность |
|---|---|
| `proto/` | gRPC-контракты; сгенерированный код в `internal/gen` |
| `cmd/{gateway,orders,catalog,cart}` | сборка зависимостей каждого бинарника |
| `internal/{order,catalog,cart}` | модели, ошибки, интерфейсы репозиториев |
| `internal/service` | бизнес-логика |
| `internal/repository/{postgres,memory}` | хранение; `memory` для тестов без базы |
| `internal/grpcapi` | gRPC-серверы и клиенты поверх контрактов |
| `internal/rpc` | ошибки через gRPC, request ID, тайм-ауты, health, graceful shutdown |
| `internal/handler`, `internal/auth` | HTTP и JWT в gateway |
| `migrations/` | SQL-миграции (goose) каждого сервиса |

## Тесты

```bash
go test ./...            # unit и API, база не нужна
make test-integration    # плюс репозитории на настоящем PostgreSQL в Docker
```

- unit: `internal/service`, `internal/config`, `internal/rpc`;
- API: `internal/handler`: router, JWT и три настоящих gRPC-сервера в памяти процесса;
- интеграционные: общий набор `internal/repository/repotest` для memory и PostgreSQL, включая параллельную смену статуса, идемпотентность и параллельный checkout.

## Ограничения

Один клиент API из настроек, без ролей. gRPC внутри сети без TLS и авторизации. Списки без пагинации. Товары нельзя изменить или удалить. Повторный `POST /api/v1/orders` создаёт второй заказ.

`make proto` перегенерирует код контрактов, `make swagger` документацию HTTP.
