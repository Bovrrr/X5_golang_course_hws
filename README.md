# X5_golang_course_hws

Домашние задания курса «Разработка на Go» (X5).

| Урок | Папка | Темы |
|---|---|---|
| 2 | [`lesson-02`](lesson-02/) | типы, `if`, `for`/`range`, `switch`, UTF-8 и `rune`, переполнение `int64` |
| КР 1 | [`kr-01`](kr-01/) | backend-сервис заказов: слои, REST API на `chi`, `slog`, middleware, Swagger, unit-тесты |

Каждая задача — отдельный Go-модуль (Go 1.22+). Запуск всех тестов урока:

```bash
cd lesson-02
for d in 0*/; do (cd "$d" && go test -v ./...); done
```
