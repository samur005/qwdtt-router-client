# API qWDTT Router Client (`/api/v1`)

Спецификация Этапа 1. Реализация начнётся на Этапе 2. Поведение сети и модулей — в [`ARCHITECTURE.md`](ARCHITECTURE.md). Протокольные форматы ссылок и подписок — только те, что подтверждены в [`RESEARCH.md`](RESEARCH.md).

API одно и то же для KeeneticOS и для будущего адаптера OpenWrt. На этапе запуска реализуется и проверяется на Keenetic (bind на адреса `br0`/`br1` + localhost, порт по умолчанию `8787`).

Базовый префикс: `http://<lan-ip>:8787/api/v1`. Web UI — тот же origin.

## 1. Общие правила

### 1.1. Транспорт и представление

- HTTPS на Этапе 2 не обязателен: сервис слушает только LAN и loopback (см. §2). Если позже включат TLS, схемы не меняются.
- Все тела запросов и ответов — `application/json; charset=utf-8`, кроме экспорта логов (`text/plain` по запросу).
- Время — UTC в RFC 3339 (`2026-11-30T22:35:12Z`).
- Идентификаторы ресурсов — строковые ULID/UUID, стабильные после создания.
- Списки по умолчанию без глубокой пагинации (объём на роутере мал). Если элементов > 200, ответ включает `nextCursor`.
- Методы: `GET` без побочных эффектов; `POST` создание или действие; `PUT` полная замена ресурса; `PATCH` частичное обновление; `DELETE` удаление.
- Заголовок `Accept` не обязателен. `X-Request-Id` (если клиент прислал) копируется в ответ; иначе сервер генерирует свой и тоже возвращает.

### 1.2. Единый конверт ошибки

Любая ошибка (кроме пустого `204` не применяется — ошибки всегда с телом):

```json
{
  "error": {
    "code": "validation_error",
    "message": "поле peer обязательно",
    "details": [
      { "field": "peer", "issue": "required" }
    ],
    "requestId": "01HZX..."
  }
}
```

`message` — человекочитаемо, без секретов. `details` опционален.

| HTTP | `code` | Когда |
|---|---|---|
| 400 | `validation_error` | схема, формат ссылки, неподдерживаемая схема URI |
| 400 | `unsupported_format` | импорт не из белого списка форматов |
| 401 | `unauthorized` | нет или протухла сессия |
| 403 | `forbidden` | сессия есть, но действие запрещено; CSRF |
| 403 | `csrf_failed` | неверный или отсутствующий CSRF-токен |
| 404 | `not_found` | неизвестный id |
| 409 | `conflict` | удаление активного профиля на живом соединении; занят ресурс |
| 409 | `state_conflict` | команда несовместима с машиной состояний (например `connect` во время `STOPPING`) |
| 409 | `resource_busy` | не удалось зарезервировать table/mark/ifname |
| 422 | `protocol_rejected` | core вернул `DENIED:*` / несовместимый ответ |
| 429 | `rate_limited` | слишком частые login или connect |
| 500 | `internal_error` | внутренняя ошибка (в теле нет стека и секретов) |
| 503 | `not_ready` | процесс ещё поднимается, `/opt` не готов |

Успешные ответы — непосредственно JSON-ресурс или обёртка коллекции:

```json
{
  "items": [ ],
  "total": 0
}
```

Действия (`/connect`, `/disconnect`, часть `/auth`) возвращают актуальный статус или `{ "ok": true, ... }`.

### 1.3. Маскирование секретов

В **любом** JSON-ответе, audit и `app.log` поля (любой вложенности) с именами `password`, `pass`, `hashes`, `vkHashes`, `vk`, `hash`, `cookie`, `cookies`, `token`, `secret`, `csrfToken` (кроме отдельного CSRF-endpoint, см. §3) заменяются:

- пустое значение остаётся пустым;
- непустое — строка `"********"`;
- массивы hash — `["********"]` той же длины, что исходный (длину можно оставить, значения нет).

Исключения:

- `GET /api/v1/auth/csrf` возвращает актуальный `csrfToken` (это не секрет подключения, но токен не пишется в audit/логи);
- импорт ссылки принимается в запросе целиком, в ответе ссылка не эхоится открытым текстом (только разбор: host, ports, имя, маска pass/hashes).

Query string не используется для паролей. Логи доступа пишут path без query, если в query могли оказаться токены.

## 2. Доступ и аутентификация

### 2.1. Bind

По умолчанию слушаем `127.0.0.1:8787` и адреса IPv4 интерфейсов `br0` и (если `settings.bindSecondaryLan=true`) `br1`. На KN-1913 это `192.168.10.1` и опционально `10.1.30.1`.

**Не** слушаем `0.0.0.0` и адрес WAN `eth3` по умолчанию. Изменение bind — через `settings`, применяется после проверки, что адрес принадлежит LAN-интерфейсу.

Запросы с источника вне сетей `br0`/`br1` и не localhost отвергаются ещё до сессии (`403 forbidden`), даже если кто-то перенаправит порт.

### 2.2. Модель входа

Отдельный пароль Web UI (не пароль туннеля и не обязательный логин Keenetic). Хранится в `secrets.json` как хеш (на реализации: Argon2id или bcrypt, соль уникальна). При первом запуске, пока пароль не задан, доступны только:

- `GET /api/v1/health`
- `GET /api/v1/auth/setup-required`
- `POST /api/v1/auth/setup` (задать пароль; далее setup закрывается)

После setup все остальные `/api/v1/*` требуют сессию, кроме `GET /api/v1/health` (минимальный liveness без внутренних деталей).

Сессия: cookie `qwdtt_session` (HttpOnly, SameSite=Lax, Path=/, Secure только если включён TLS, Max-Age по settings, default 7 суток). Идентификатор сессии — случайные 32 байта, на сервере хранится только хеш. Logout инвалидирует cookie.

Ограничение login: 5 неудачных попыток с одного IP за 10 минут → `429`.

### 2.3. CSRF

Web UI и API на одном origin. Для всех методов кроме `GET`, `HEAD`, `OPTIONS` требуется заголовок `X-CSRF-Token`, равный токену из `GET /api/v1/auth/csrf`. Токен привязан к сессии, длина ≥ 32 байт, ротируется при login и logout.

Запросы без сессии на state-changing методы — `401`, с сессией без CSRF — `403 csrf_failed`.

Клиенты same-origin (браузер) всегда используют CSRF. Для будущих локальных автоматизаций можно выпустить `Authorization: Bearer` (токен в `secrets`, тоже 0600); такой запрос с loopback может быть освобождён от CSRF, но не от auth. В Этапе 2 достаточно cookie+CSRF.

### 2.4. Аудит

Файл `/opt/etc/qwdtt-router/logs/audit.log` (строка JSON на событие): время, `requestId`, действие, id ресурса, IP источника, результат (`ok` / код ошибки). Без паролей, hash, тел ссылок. События: login/logout/setup, connect/disconnect, CRUD профилей/серверов/подписок/правил/устройств, смена settings, включение Kill Switch, firewall rollback, FATAL_AUTH.

## 3. `/api/v1/auth` и `/health`

### `GET /api/v1/health`

Без сессии. Процесс жив.

```json
{ "status": "ok", "version": "0.0.0", "uptimeSeconds": 12 }
```

Если внутреннее ядро ещё не готово — `503` с `code: "not_ready"`, но процесс при этом отвечает.

### `GET /api/v1/auth/setup-required`

```json
{ "setupRequired": true }
```

### `POST /api/v1/auth/setup`

```json
{ "password": "••••••••", "passwordConfirm": "••••••••" }
```

Пароль не короче 8 символов. Если setup уже выполнен — `409 conflict`. Успех: сессия + CSRF, как при login. Поле `password` в лог не пишется.

### `POST /api/v1/auth/login`

```json
{ "password": "••••••••" }
```

Успех `200`:

```json
{
  "ok": true,
  "csrfToken": "<token>",
  "expiresAt": "2026-12-07T22:35:12Z"
}
```

Плюс Set-Cookie. Ошибка пароля — всегда `401 unauthorized` с одним и тем же сообщением.

### `POST /api/v1/auth/logout`

Сессия + CSRF. `200 { "ok": true }`, cookie сбрасывается.

### `POST /api/v1/auth/password`

Смена пароля UI: `{ "currentPassword": "…", "newPassword": "…" }`. Инвалидирует прочие сессии.

### `GET /api/v1/auth/csrf`

Сессия обязательна. `{ "csrfToken": "<token>" }`.

### `GET /api/v1/auth/session`

```json
{ "authenticated": true, "expiresAt": "2026-12-07T22:35:12Z", "sourceIp": "192.168.10.23" }
```

## 4. `/api/v1/status` и управление соединением

### `GET /api/v1/status`

Сводка для Dashboard.

```json
{
  "state": "CONNECTED",
  "stateChangedAt": "2026-11-30T22:40:00Z",
  "message": "",
  "profileId": "01HZX...",
  "profileName": "Дом",
  "serverId": "01HZY...",
  "serverHost": "vpn.example.com",
  "mode": "raw",
  "tun": {
    "name": "qwdtt0",
    "address": "10.70.0.2",
    "mtu": 1300,
    "up": true
  },
  "network": {
    "table": 25180,
    "fwmark": "0x5144",
    "wan": "eth3",
    "lan": ["br0", "br1"]
  },
  "autostart": true,
  "killSwitch": false,
  "lastReconnectAt": null,
  "reconnectCount": 0,
  "error": null
}
```

`state` — только значения машины состояний: `STOPPED`, `STARTING`, `CONNECTED`, `DEGRADED`, `RECONNECTING`, `STOPPING`, `ERROR`.

`tun.address` и host сервера видны; паролей нет. Если секреты случайно попали в `message` от core, адаптер маскирует их до выдачи.

### `POST /api/v1/connect`

```json
{
  "profileId": "01HZX...",
  "serverId": null,
  "mode": "inherit"
}
```

- `profileId` опционален: по умолчанию активный профиль.
- `serverId` опционален: иначе активный сервер профиля.
- `mode`: `raw` | `wireguard` | `inherit` (из профиля/settings; на KN-1913 inherit default = `raw`).

Успешный приём в работу — `202` с тем же телом, что `/status` (состояние обычно `STARTING`). Отказ при `STOPPING` — `409 state_conflict`. Фатальный отказ резерва mark/table — `409 resource_busy`. `DENIED:*` после попытки — состояние `ERROR`, HTTP `422 protocol_rejected`, `error.details` с нормализованной причиной (`wrong_password` / `expired` / `device_mismatch` / `other`), без эха пароля.

### `POST /api/v1/disconnect`

Тело не обязательно: `{ "reason": "user" }`. `202` + `/status` (`STOPPING` или уже `STOPPED`). Всегда инициирует безопасный откат своих правил.

## 5. `/api/v1/profiles`

Профиль в ответах (секреты замаскированы):

```json
{
  "id": "01HZX...",
  "name": "Дом",
  "enabled": true,
  "active": true,
  "mode": "inherit",
  "workers": 9,
  "noDtls": false,
  "turnTcp": false,
  "origin": "manual",
  "subscriptionId": null,
  "activeServerId": "01HZY...",
  "servers": [
    {
      "id": "01HZY...",
      "name": "VPS",
      "host": "203.0.113.10",
      "dtlsPort": 56000,
      "rawPort": 56003,
      "listenPort": 9000,
      "wgPort": 56001,
      "password": "********",
      "hashes": ["********"],
      "hashCount": 2
    }
  ],
  "createdAt": "2026-11-30T22:00:00Z",
  "updatedAt": "2026-11-30T22:00:00Z"
}
```

`hashCount` позволяет UI показать число hash без раскрытия значений. `wgPort` справочный (клиенту датапафа может быть не нужен, см. исследование).

### `GET /api/v1/profiles`

Коллекция. Query: `?active=true`, `?subscriptionId=`.

### `GET /api/v1/profiles/{id}`

Один профиль. `404` если нет.

### `POST /api/v1/profiles`

Создание вручную. Тело: `name`, опционально `mode`, `workers`, `servers[]` (при создании **допускаются** открытые `password`/`hashes` только во входе). Ответ — маскированный профиль. `workers`, если задан: целое > 0; если не кратно 9, `400` с пояснением (совместимость с клиентами, где группа воркеров кратна 9) либо в settings разрешён режим `workersWarnOnly` — тогда `200` + `warnings[]`. По умолчанию на Этапе 2 — строгая кратность 9.

### `PUT /api/v1/profiles/{id}` / `PATCH /api/v1/profiles/{id}`

Обновление. Поля с `"********"` **не** перезаписывают секрет. Чтобы сменить пароль/hash, клиент присылает новые реальные значения. Пустой массив `hashes` — явная очистка (с валидацией: подключение без hash обычно бесполезно, предупреждение).

Профиль `origin=subscription` при политике `detach`: первое ручное изменение отвязывает от подписки (audit).

### `DELETE /api/v1/profiles/{id}`

`409 conflict`, если профиль активен в состояниях кроме `STOPPED`/`ERROR`.

### `POST /api/v1/profiles/import`

Импорт одной ссылки или JSON-профиля.

```json
{ "link": "qwdtt://config?name=Дом&peer=203.0.113.10:56000&pass=…&hashes=…", "name": null }
```

Допустимые схемы — только белый список ARCHITECTURE §7. Ответ: созданный (маскированный) профиль + `warnings[]` (например, в colon-ссылке порт `56002` похож на admin-порт). Сама ссылка в ответе не повторяется.

### `POST /api/v1/profiles/{id}/activate`

Делает профиль активным (без обязательного connect).

### `POST /api/v1/profiles/{id}/backup`

Сразу создаёт снимок в `backups/`. `{ "ok": true, "backupId": "…" }`. Восстановление — `POST /api/v1/profiles/{id}/restore` с `{ "backupId": "…" }` (секреты не покидают диск в открытом виде).

## 6. `/api/v1/servers`

Серверы могут существовать внутри профиля (вложенность выше) и как отдельные ресурсы для удобства UI.

### `GET /api/v1/servers?profileId=`

### `POST /api/v1/profiles/{id}/servers`

Добавить сервер. Тело: `host`, порты, `password`, `hashes`, `name`.

### `PATCH /api/v1/servers/{id}` / `DELETE /api/v1/servers/{id}`

Удаление последнего сервера профиля — `409`. Удаление активного сервера на живом соединении — `409`.

### `POST /api/v1/servers/{id}/activate`

Активный сервер профиля. На CONNECTED смена сервера требует отдельного reconnect (либо API делает `state_conflict` и просит явно `/connect`).

### `POST /api/v1/servers/{id}/hashes`

Добавить hash из join-ссылки VK: `{ "value": "https://vk.com/call/join/…" }`. Сервер нормализует в hash (как `normalizeVKHash` в исследовании). Не создаёт новый профиль.

## 7. `/api/v1/subscriptions`

```json
{
  "id": "01HZS...",
  "name": "My VPN",
  "url": "https://example.com/sub",
  "description": "Подписка · бессрочно",
  "trafficUsedMb": 120.5,
  "trafficLimitMb": 0,
  "version": 1,
  "updatedAt": "2026-11-30T22:00:00Z",
  "lastFetch": "2026-11-30T22:10:00Z",
  "lastError": null,
  "profileIds": ["01HZX..."]
}
```

URL без встроенных паролей желателен; если токен оказался в URL, в ответах он маскируется (query `token`/`key`/`access_token` заменяются на `********`).

### `GET /api/v1/subscriptions`

### `POST /api/v1/subscriptions`

`{ "url": "https://…", "name": "опционально" }`. Сервер сам делает fetch с `User-Agent: qWDTT-Subscription/1.0`, разбирает JSON или Base64(JSON) с полями `subscriptionName`, `groupName`, `description`, `trafficUsedMb`, `trafficLimitMb`, `updatedAt`, `version`, `profiles` или `servers`. Элементы: `name`, `peer`, `hashes`/`vkHashes`, `workers`/`workersPerHash`, `port`/`listenPort`, `password`/`pass`. Хеши обязательны (как в qWDTT-linux). Успех создаёт подписку и набор профилей. Обновление **заменяет** профили этой подписки.

Невалидное тело — `400` / `unsupported_format`, без частичных профилей (транзакция).

### `POST /api/v1/subscriptions/{id}/refresh`

Повторный fetch, та же семантика замены. Если IP endpoint изменился — routing-engine обновляет bypass до переключения (ARCHITECTURE §12).

### `DELETE /api/v1/subscriptions/{id}`

Query `?deleteProfiles=true|false` (default false: профили остаются, `origin` становится `manual`, `subscriptionId` снимается).

## 8. `/api/v1/devices`

```json
{
  "id": "01HZD...",
  "name": "laptop",
  "hostname": "laptop",
  "mac": "aa:bb:cc:dd:ee:ff",
  "ipv4": ["192.168.10.23"],
  "ipv6": [],
  "interface": "br0",
  "source": "neigh",
  "lastSeen": "2026-11-30T22:40:00Z",
  "comment": "",
  "manual": false
}
```

MAC в ответах канонически lowercase с двоеточиями. `source`: `manual` | `neigh` | `dhcp-observed`.

### `GET /api/v1/devices`

Query: `?interface=br0|br1`, `?source=`.

### `POST /api/v1/devices/scan`

Запускает один проход обнаружения (`ip neigh` на `br0`/`br1` и опциональный DHCP-provider). `202` + актуальный список. Ручные записи не удаляются и не переименовываются.

### `POST /api/v1/devices`

Ручное добавление: `name`, `mac` и/или `ipv4`, `interface`, `comment`. Нужен хотя бы MAC или IPv4.

### `PATCH /api/v1/devices/{id}` / `DELETE /api/v1/devices/{id}`

Удаление устройства, на которое ссылаются включённые routing rules — `409 conflict` (сначала выключить/удалить правила или передать `?force=true`, тогда правила disable).

## 9. `/api/v1/routing/rules` и глобальный режим

```json
{
  "id": "01HZR...",
  "name": "Гости в VPN",
  "enabled": true,
  "priority": 100,
  "action": "vpn",
  "selector": {
    "type": "device",
    "deviceId": "01HZD...",
    "mac": null,
    "ipv4": null,
    "ipv6": null,
    "cidr": null,
    "domain": null,
    "domainList": null,
    "protocol": null,
    "port": null
  },
  "comment": "",
  "updatedAt": "2026-11-30T22:40:00Z"
}
```

`selector.type`: `device` | `mac` | `ipv4` | `ipv6` | `cidr` | `domain` | `domainList` | `protocolPort`. Для `protocolPort`: `protocol` = `tcp`|`udp`, `port` = `"443"` или `"1000-2000"`. Для `domainList` — массив имён или id списка из dns-manager.

`action`: `vpn` | `direct`.

Правила с `type=ipv6` на KN-1913 в RAW-режиме принимаются в хранилище, но `enabled=true` даёт `400` / предупреждение `ipv6_not_supported_in_raw`, пока датапаф IPv6 не подтверждён (ARCHITECTURE §15).

### `GET /api/v1/routing`

```json
{
  "mode": "direct-default",
  "rules": { "items": [], "total": 0 }
}
```

`mode`: `vpn-default` | `direct-default` | `exceptions-only`.

### `PUT /api/v1/routing/mode`

`{ "mode": "vpn-default" }`. Горячее применение без рестарта core, если соединение уже живое.

### `GET /api/v1/routing/rules`

Сортировка по `priority` возрастанию.

### `POST /api/v1/routing/rules`

### `PUT /api/v1/routing/rules/{id}` / `PATCH` / `DELETE`

### `POST /api/v1/routing/rules/reorder`

`{ "ids": ["…", "…"] }` — новый порядок приоритетов (0, 10, 20… или сохранение явных значений, пересчитанных по индексу). Горячее применение.

Любое успешное изменение правил в CONNECTED/DEGRADED применяет firewall/ipset без рестарта core. Сбой apply — `500` + попытка отката **только** последнего дельта-набора своих правил, соединение не рвётся намеренно.

## 9.1. `/api/v1/routing/presets`

Готовые и пользовательские пресеты маршрутизации. Пресет материализуется в правила `routing-engine` (CIDR и/или `selector.type=domainList`) и, для доменов, в список dns-manager для синхронизации `QWDTT_DOM_VPN` / `QWDTT_DOM_DIRECT`.

Встроенные пресеты (удалить их нельзя, только включить/выключить):

| id | Действие | Содержимое |
|---|---|---|
| `local-private-direct` | `direct` | RFC1918 `10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16` и link-local `169.254.0.0/16` |
| `ru-gov-direct` | `direct` | Госуслуги, ФНС, mos.ru, ЦБ, Почта России, РЖД, СФР и соседние госдомены |
| `ru-banks-direct` | `direct` | Сбер, Т-Банк / Тинькофф, ВТБ, Альфа, Газпромбанк, Райффайзен, Ozon Финансы, ЮMoney, СБП (НСПК) |
| `ru-services-direct` | `direct` | Яндекс, VK, MAX, Mail.ru, Ozon, Wildberries, Avito, Кинопоиск, 2GIS, Rutube, Дзен |
| `ru-whitelist-direct` | `direct` | Единый белый список ключевых сервисов из списков выше — одним переключателем |

### `GET /api/v1/routing/presets`

`{ "items": [ { "id", "name", "description", "action", "kind", "enabled", "priority", "cidrs", "domains", "sourceUrl", "editable" } ], "total": N }`

### `POST /api/v1/routing/presets/{id}/enable` / `POST …/disable`

Или `PATCH /api/v1/routing/presets/{id}` с `{ "enabled": true }`. Идемпотентно: повторное включение пересобирает правила пресета, чужие правила не трогает.

### `POST /api/v1/routing/presets/import`

Импорт своего списка доменов и/или CIDR:

```json
{
  "name": "Мой список",
  "action": "direct",
  "text": "example.com\n10.8.0.0/24",
  "url": "https://example.com/list.txt",
  "enable": true
}
```

Достаточно `text` или `url` (plain text, по строке домен или CIDR, комментарии `#`, опционально первая строка `action: vpn|direct`, формат hosts `0.0.0.0 domain`). `action`: `direct` или `vpn`. Успех `201` создаёт пресет `kind=custom`. Встроенные id этим методом не перезаписываются.

### `POST /api/v1/routing/presets/{id}/refresh`

Повторно скачивает `sourceUrl` у своего пресета и заменяет содержимое.

### `DELETE /api/v1/routing/presets/{id}`

Только `kind=custom`. Встроенные — `403 forbidden`.

## 10. `/api/v1/dns`


```json
{
  "leakProtect": true,
  "vpnResolver": "tunnel",
  "directResolver": "system",
  "forwarderPort": 0,
  "warnings": [
    "Доменные правила не действуют для устройств с DoH/DoT или DNS мимо роутера."
  ],
  "lists": [
    {
      "id": "01HZL...",
      "name": "CDN",
      "domains": ["example.com"],
      "updatedAt": "2026-11-30T22:00:00Z"
    }
  ]
}
```

`vpnResolver`: `tunnel` (DNS из `RAWCONF` / WG-конфига, если есть) | `system` | `explicit` (+ поле `vpnResolverAddr`). `directResolver`: `system` | `explicit`. `leakProtect` включает redirect DNS только для `QWDTT_SRC_VPN`, не для всей LAN и не для адресов роутера.

### `GET /api/v1/dns`

Всегда включает `warnings` про DoH/DoT и внешний DNS — UI обязан показать это на странице DNS и Routing.

### `PUT /api/v1/dns` / `PATCH /api/v1/dns`

Политики. При остановке клиента модуль снимает свои redirect; штатный DNS Keenetic не переписывается файлами вне `/opt`.

### `GET /api/v1/dns/lists` / `POST` / `PATCH /api/v1/dns/lists/{id}` / `DELETE`

Списки доменов, на которые ссылаются routing rules.

### `GET /api/v1/dns/resolved?listId=` или `?domain=`

Отладка: какие IP сейчас в ipset для домена, TTL, источник (A/CNAME). Только адреса, без секретов.

## 11. `/api/v1/statistics`

```json
{
  "state": "CONNECTED",
  "profileName": "Дом",
  "serverHost": "203.0.113.10",
  "mode": "raw",
  "connectedSince": "2026-11-30T22:40:00Z",
  "uptimeSeconds": 3600,
  "processUptimeSeconds": 7200,
  "rxBytes": 1048576,
  "txBytes": 4096,
  "rxPackets": 1000,
  "txPackets": 800,
  "rxBps": 12000,
  "txBps": 3000,
  "reconnectCount": 1,
  "lastReconnectAt": "2026-11-30T21:00:00Z",
  "lastError": null,
  "health": {
    "endpointReachable": true,
    "lastTunRxAt": "2026-11-30T22:41:00Z",
    "coreAlive": true
  }
}
```

Счётчики с `qwdtt0` и, если есть, с core-adapter. Если TUN отсутствует (`STOPPED`), байты — `0` либо последняя защёлка с явным `tunUp: false`.

## 12. `/api/v1/logs`

### `GET /api/v1/logs`

Query: `?source=app|audit|core`, `?level=info|warn|error`, `?limit=200`, `?before=` (cursor времени).

```json
{
  "items": [
    {
      "time": "2026-11-30T22:41:00Z",
      "level": "info",
      "source": "app",
      "message": "state CONNECTED"
    }
  ]
}
```

Сообщения уже без секретов. Нет сырых URI с паролем.

### `GET /api/v1/logs/raw?source=audit`

`text/plain`, тот же ACL и маскирование. Для UI «скачать журнал».

## 13. `/api/v1/settings`

Публичная (без секретов) проекция:

```json
{
  "defaultMode": "raw",
  "autostart": false,
  "killSwitch": false,
  "wanInterface": "eth3",
  "lanInterfaces": ["br0", "br1"],
  "bindSecondaryLan": true,
  "listenPort": 8787,
  "tunName": "qwdtt0",
  "deviceIdSuffix": "kn-1913",
  "workersDefault": 9,
  "workersStrictMultipleOf9": true,
  "subscriptionOverride": "detach",
  "dnsLeakProtect": true,
  "sessionDays": 7,
  "minFreeOptMib": 32,
  "tablePool": [25180, 25181, 25182],
  "fwmarkPool": ["0x5144", "0x5145"],
  "reservedForbidden": {
    "fwmark": ["0x3001", "0xffffa00", "0xffffaaa"],
    "tables": [301, 4096, 16386, 16394],
    "interfaces": ["t2s1"],
    "chainPrefixes": ["_NDM_"],
    "chains": ["HRNEO_CONNMARK"]
  }
}
```

`reservedForbidden` в ответе **только для чтения** (документирует защиту эталонного KN-1913). Клиент API не может снять эти запреты.

### `GET /api/v1/settings`

### `PATCH /api/v1/settings`

Изменяемы: режим по умолчанию, автозапуск, KS, bindSecondaryLan, listenPort (с проверкой занятости), tunName (только в `STOPPED`), workersDefault, флаги подписок/DNS, sessionDays, minFreeOptMib. Смена `wanInterface`/`lanInterfaces` — с валидацией, что интерфейсы существуют. Смена пулов table/mark — только если новые значения не в `reservedForbidden` и не заняты; на живом соединении — `409 state_conflict`.

`device_id` целиком через API не переписывается случайно (риск `device_mismatch`); отдельный `POST /api/v1/settings/rotate-device-id` с явным подтверждением `{ "confirm": true }`, только в `STOPPED`.

Пароль UI меняется только через `/api/v1/auth/password`.

## 14. Коды состояния и идемпотентность действий

| Действие | Повтор |
|---|---|
| `POST /connect` в `CONNECTED` тем же профилем | `200` + текущий status, без рестарта |
| `POST /connect` другим профилем в `CONNECTED` | `409 state_conflict` (нужен disconnect или `?force=true`, который сначала STOPPING) |
| `POST /disconnect` в `STOPPED` | `200` + status, без ошибки |
| `POST /subscriptions/{id}/refresh` | полная замена профилей подписки |

## 15. Соответствие страницам Web UI

| Страница | Эндпоинты |
|---|---|
| Dashboard | `/status`, `/statistics`, `/connect`, `/disconnect`, `/logs?limit=` |
| Profiles | `/profiles`, `/profiles/import` |
| Servers | `/servers`, `/servers/{id}/hashes` |
| Devices | `/devices`, `/devices/scan` |
| Routing | `/routing`, `/routing/mode`, `/routing/rules`, `/routing/presets`, `/routing/presets/import` |
| DNS | `/dns`, `/dns/lists`, `/dns/resolved` |
| Logs | `/logs`, `/logs/raw` |
| Settings | `/settings`, `/auth/password` |

Web UI — отдельное приложение по адресу LAN:`8787`, не выдаётся за интерфейс Keenetic (ARCHITECTURE §8.8).

## 16. Будущий OpenWrt

Тот же `/api/v1`. Отличия адаптера (bind на `br-lan`, nft вместо iptables, procd) скрыты за теми же полями `network` и `settings`. LuCI будет ходить только в этот API/ограниченный RPC, без произвольного shell. До портирования после запуска KeeneticOS эти отличия в реализации отсутствуют.
