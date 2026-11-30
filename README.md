# qWDTT Router Client

Универсальный **клиент qWDTT** для роутеров. Сначала реализуется и запускается на **KeeneticOS + Entware**; OpenWrt — второй адаптер за тем же API, после запуска на Keenetic.

- **KeeneticOS + Entware** (главный приоритет: Keenetic Giga KN-1913, MT7621, MIPS32r2, ядро Linux 4.9, `mipsel-3.4_kn`; также сборки ARMv7 и ARM64).
- **OpenWrt 24.10 / 25.12** (отложено: `procd`, `fw4`/nftables, LuCI через `/api/v1`).

Клиент подключает роутер к личному qWDTT/WDTT-серверу через VK TURN (DTLS / RTP-обфускация `WDTT-WRAP-v1`) и направляет выбранный трафик LAN в туннель `qwdtt0`. Default route таблицы `main` не меняется.

## Цели

- Одно ядро и платформенные адаптеры: на Keenetic — iptables, ipset, `netfilter.d`, каталог `/opt/etc/qwdtt-router/`.
- Ссылки `wdtt://`, `qwdtt://config?…`, `wdtt://`+Base64(JSON) и JSON-подписки с `User-Agent: qWDTT-Subscription/1.0`.
- Режимы туннеля: **RAW-IP** (рекомендуемый default на KN-1913 / Linux 4.9) и **WireGuard** (на Keenetic — userspace, без ожидания модуля ядра).
- Статические бинарники `CGO_ENABLED=0` — без зависимости от `/opt/lib/ld-2.27.so`.
- Отдельный локальный Web UI (не выдаётся за интерфейс Keenetic) и версионированный `/api/v1`.
- Свои mark, таблица маршрутов и цепочки `QWDTT_*` с проверкой занятости и откатом только своих правил; чужие ресурсы KN-1913 (`t2s1`, `_NDM_*`, `HRNEO_CONNMARK` и зафиксированные mark/table) не трогаются.

## Текущий статус

**Этап 2 завершён (ядро, хранилище, менеджер соединений, Keenetic-бэкенд, `/api/v1`, тесты и кросс-сборка).**

Реализовано:

- Лицензия GPL-3.0-or-later (`LICENSE`, `NOTICE`) с атрибуцией upstream GPL-клиентов SpaceNeuroX и code2fingers. Код LucX (PolyForm) и SemerDevLab (без лицензии) не копировался.
- Модуль `github.com/samur005/qwdtt-router-client` и пакеты `cmd/qwdtt-router`, `internal/core` (реальный datapath qWDTT), `internal/profiles`, `internal/connection`, `internal/routing`, `internal/platform/keenetic`, `internal/store`, `internal/api`, `internal/stats`, `internal/logs`.
- Датапаф: RAW-IP по умолчанию через `/dev/net/tun`, `GETCONF_RAW` / `GETCONF` / `AUTH`, `WDTT-WRAP-v1` (HKDF-SHA256 + ChaCha20-Poly1305 + RTP), DTLS / VK TURN, userspace WireGuard. Фейкового туннеля нет: без живого qWDTT-сервера и TUN процесс не перейдёт в `CONNECTED`.
- Атомарный JSON-store (`0600` для секретов), парсеры подтверждённых URI/подписок, маскирование паролей/ключей/hashes в API и логах.
- Машина состояний `STOPPED` / `STARTING` / `CONNECTED` / `DEGRADED` / `RECONNECTING` / `STOPPING` / `ERROR`, exponential backoff, rollback только своих правил Keenetic.
- HTTP API на `127.0.0.1:8787` (настраивается): сессия/токен, CSRF, единый конверт ошибок, аудит.

Web UI и пакет Entware/IPK, живая проверка на KN-1913 и установка `netfilter.d` / `S99qwdtt-router` — Этап 3.

Документы: [`docs/RESEARCH.md`](docs/RESEARCH.md), [`docs/ARCHITECTURE.md`](docs/ARCHITECTURE.md), [`docs/API.md`](docs/API.md).

## Локальный запуск (Linux)

Нужны Go 1.26+, `/dev/net/tun` (для реального туннеля) и доступный qWDTT-сервер. API можно поднять без сервера: состояние останется `STOPPED`, пока не будет вызван `/api/v1/connect`.

```bash
# каталог данных (по умолчанию /opt/etc/qwdtt-router)
export QWDTT_DATA_DIR="$PWD/tmp-data"
export QWDTT_BIND=127.0.0.1:8787

go run ./cmd/qwdtt-router -data-dir "$QWDTT_DATA_DIR" -bind "$QWDTT_BIND"
```

Первый вход: `POST /api/v1/auth/setup` с телом `{"password":"..."}` (минимум 8 символов). Дальше — сессионная cookie `qwdtt_session` и заголовок `X-CSRF-Token` для изменяющих запросов (для `Authorization: Bearer` CSRF не требуется).

```bash
curl -s http://127.0.0.1:8787/api/v1/health
curl -s -c cookies -d '{"password":"changeme1"}' -H 'Content-Type: application/json' \
  http://127.0.0.1:8787/api/v1/auth/setup
```

## Сборка

Статическая кросс-сборка (`CGO_ENABLED=0`). Бинарники пишите в `/tmp/qwdtt-build` и **не коммитьте** в git.

```bash
mkdir -p /tmp/qwdtt-build

# linux/amd64
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
  go build -trimpath -ldflags='-s -w' -o /tmp/qwdtt-build/qwdtt-router-linux-amd64 ./cmd/qwdtt-router

# Keenetic mipsel (KN-1913): MIPS32 soft-float
CGO_ENABLED=0 GOOS=linux GOARCH=mipsle GOMIPS=softfloat \
  go build -trimpath -ldflags='-s -w' -o /tmp/qwdtt-build/qwdtt-router-linux-mipsle ./cmd/qwdtt-router

# Keenetic ARMv7
CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=7 \
  go build -trimpath -ldflags='-s -w' -o /tmp/qwdtt-build/qwdtt-router-linux-armv7 ./cmd/qwdtt-router

# Keenetic / общее ARM64
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 \
  go build -trimpath -ldflags='-s -w' -o /tmp/qwdtt-build/qwdtt-router-linux-arm64 ./cmd/qwdtt-router

file /tmp/qwdtt-build/qwdtt-router-linux-*
```

Тесты и vet:

```bash
go test -v ./...
go vet ./...
```

CI (`.github/workflows/ci.yml`) прогоняет `go vet`, `go test` и ту же матрицу сборок.

## Платформы сборок

| Цель | Go | Пакет |
|---|---|---|
| Keenetic mipsel (KN-1913) | `linux/mipsle`, `GOMIPS=softfloat` | IPK `mipsel-3.4-kn` (Этап 3) |
| Keenetic ARMv7 | `linux/arm`, `GOARM=7` | IPK `armv7-3.2-kn` (Этап 3) |
| Keenetic AArch64 | `linux/arm64` | IPK `aarch64-3.10-kn` (Этап 3) |
| OpenWrt 24.10 / 25.12 | mipsle / mips / arm / arm64 | позже, после запуска на KeeneticOS |

## Лицензия

Проект распространяется под **GNU GPL-3.0-or-later**. См. [`LICENSE`](LICENSE) и атрибуцию upstream в [`NOTICE`](NOTICE). Исходники под PolyForm Noncommercial и деревья без указанной лицензии не копируются.
