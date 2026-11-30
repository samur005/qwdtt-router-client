# Архитектура qWDTT Router Client

Документ Этапа 1. Кода приложения в этом коммите нет: здесь зафиксированы модули, хранение, сеть и ограничения, по которым начнётся реализация на Этапе 2.

Протокольные факты взяты только из [`RESEARCH.md`](RESEARCH.md). Если поведение на живом KN-1913 расходится с расчётом, правится реализация и затем этот документ, а не наоборот.

## 1. Назначение и порядок платформ

qWDTT Router Client — клиент (не сервер) для личного qWDTT/WDTT-сервера. Роутер поднимает TUN, гоняет полезную нагрузку через VK TURN и направляет выбранный трафик LAN в туннель, оставляя сам роутер на прямом WAN.

**Первая платформа и главный приоритет — KeeneticOS + Entware.** Эталонное устройство: Keenetic Giga **KN-1913**. В той же линейке сразу закладываются сборки для Keenetic **ARMv7** и **ARM64** (`CGO_ENABLED=0`), с тем же layout `/opt` и тем же сетевым адаптером iptables/ipset/netfilter.d.

**OpenWrt 24.10 и 25.12** — второй платформенный адаптер за теми же внутренними интерфейсами модулей (`Platform` / `Firewall` / `Routing` / `DNS`). Он описывается кратко в §16 и **откладывается** до рабочего запуска на KeeneticOS. Поддержка OpenWrt `fw3`/iptables не планируется.

Лицензия проекта: **GNU GPL-3.0**. Допустимо переносить (с атрибуцией) код GPL-клиентов [SpaceNeuroX/qwdtt-openwrt](https://github.com/SpaceNeuroX/qwdtt-openwrt) и [code2fingers/qwdtt-openwrt](https://github.com/code2fingers/qwdtt-openwrt). Не копируются исходники под PolyForm Noncommercial (в том числе файлы LucX с таким заголовком) и код без указанной лицензии (в частности, дерево SemerDevLab). Паттерны Entware (`/opt/etc/ndm/netfilter.d`, init в `/opt/etc/init.d`) воспроизводятся самостоятельно, без копирования их дерева.

## 2. Принципы, которые нельзя нарушать

1. **Не менять default route** таблицы `main`. Весь LAN→VPN идёт через policy routing (`ip rule` + своя таблица). Роутер и его сессии VK TURN/VPS всегда выходят в WAN (`eth3` на KN-1913).
2. **Не трогать чужое.** Запрещены глобальные `iptables -F` / `iptables -X` / `ip rule flush` / `ip route flush`. Удаляются и правятся только объекты с префиксом `QWDTT_` и только те mark/table/rule, которые процесс сам зарезервировал и записал в state-файл.
3. **Не писать в корневой раздел прошивки.** Установка, логи, конфиги, TUN-скрипты — только под `/opt` (на KN-1913 Entware на `/dev/sda1`, ≈1.1 ГиБ). Перед установкой проверяются точка монтирования, свободное место и структура каталогов.
4. **Сначала проверка занятости, потом применение, при сбое — откат только своего.** Mark, table, priority `ip rule`, имя интерфейса, ipset и цепочки сканируются до `iptables -A` / `ip rule add`.
5. **Админ-доступ к роутеру не должен теряться**, в том числе при опциональном Kill Switch: SSH и веб Keenetic на адресах LAN, отдельный Web UI клиента, DNS/DHCP роутера и маршрут до endpoint остаются.
6. **Секреты не светятся** в API, логах, status и в файлах с правами шире `0600`.
7. Статический бинарник: `CGO_ENABLED=0`. На Entware нет зависимости от `/opt/lib/ld-2.27.so`.

## 3. Общая схема

Одно ядро на Go и тонкий платформенный адаптер. На Этапе 2–3 адаптер — только Keenetic/Entware. OpenWrt подключается тем же контрактом позже.

```mermaid
flowchart TB
  subgraph ui [Интерфейсы]
    WebUI["Локальный Web UI<br/>не выдаётся за UI Keenetic"]
    APIv1["HTTP /api/v1"]
    CLI["init / CLI"]
  end

  subgraph coremods [Ядро процесса]
    Auth[auth + CSRF + audit]
    PM[profile-manager]
    SM[subscription-manager]
    CM[connection-manager<br/>машина состояний]
    CA[core-adapter]
    RE[routing-engine]
    DNS[dns-manager]
    FW[firewall-manager]
    ST[statistics]
    Store[JSON store<br/>атомарная запись]
  end

  subgraph plat [Платформенный адаптер KeeneticOS]
    Tun["TUN qwdtt0<br/>/dev/net/tun"]
    IPR["ip rule / ip route<br/>таблица 25180"]
    IPT["iptables + ipset<br/>цепочки QWDTT_*"]
    NDM["/opt/etc/ndm/netfilter.d"]
    Init["S99qwdtt-router"]
  end

  subgraph datapath [Датапаф qWDTT]
    Core["qWDTT core<br/>TURN / DTLS / WRAP-v1"]
    WAN["WAN eth3 — прямой выход<br/>роутера и endpoint"]
    LAN["LAN br0 / br1"]
  end

  WebUI --> Auth
  APIv1 --> Auth
  CLI --> CM
  Auth --> PM
  Auth --> CM
  Auth --> RE
  Auth --> DNS
  Auth --> FW
  Auth --> ST
  PM --> Store
  SM --> PM
  CM --> CA
  CM --> RE
  CM --> FW
  CA --> Core
  CA --> Tun
  RE --> IPR
  RE --> DNS
  FW --> IPT
  FW --> NDM
  Core --> WAN
  LAN --> IPT
  IPT --> Tun
  Tun --> Core
```

Потоки управления идут только через модули ядра. Адаптер не вызывает произвольный shell из LuCI/Web UI: любые изменения сети — функции firewall-manager и routing-engine.

## 4. Целевое устройство KN-1913 и ресурсы, которые нельзя занимать

Зафиксировано пользователем для эталонного KN-1913 (Linux 4.9, Entware `mipsel-3.4_kn`, glibc 2.27, `/dev/net/tun` есть, `ip_forward=1`):

| Ресурс | Значение на эталоне |
|---|---|
| SoC | MediaTek MT7621, MIPS 1004Kc, MIPS32r2 |
| WAN | `eth3` |
| LAN | `br0` `192.168.10.1/24` |
| Дополнительная LAN | `br1` `10.1.30.1/24` |
| Entware | `/opt` на `/dev/sda1`, ≈1.1 ГиБ |
| Штатный DNS/шлюз LAN | адреса мостов выше; их нельзя «ломать» при остановке клиента |

Уже занято на этом роутере — **трогать запрещено**:

| Тип | Значения |
|---|---|
| fwmark | `0x3001` (интерфейс `t2s1`), `0xffffa00`, `0xffffaaa` |
| таблицы маршрутизации | `301`, `4096`, `16386`, `16394` |
| интерфейс | `t2s1` |
| цепочки iptables | все `_NDM_*`, `HRNEO_CONNMARK` |

Дополнительно не использовать имена и пути серверного пакета SemerDevLab, чтобы два продукта могли сосуществовать: бинарник/init `qwdtt` / `S99qwdtt`, каталог `/opt/etc/qwdtt`, интерфейс `wdtt0`, хук `60-qwdtt-netfilter.sh`, веб-порт `3333`.

## 5. Зарезервированные ресурсы клиента

Значения по умолчанию. Перед применением адаптер **обязан** просканировать систему; при занятости берётся следующий слот из пула или операция прерывается с ошибкой, без частичного применения.

| Ресурс | Предпочитаемое значение | Пул запасных | Как проверять |
|---|---|---|---|
| TUN | `qwdtt0` | `qwdtt1`…`qwdtt3` (не `t2s1`, не `wdtt0`) | `ip link show` |
| Таблица маршрутов | `25180` (имя `qwdtt`) | `25181`–`25189` | `ip route show table N`; отказ, если таблица из запрещённого списка |
| fwmark | `0x5144` | `0x5145`–`0x514f` | разбор `ip rule` и iptables `-m mark`; отказ для запрещённых mark |
| Приоритеты `ip rule` | диапазон `25100–25199` | следующий свободный в диапазоне | `ip rule show` |
| Цепочки | только `QWDTT_*` (см. §11) | — | не создавать имена, начинающиеся с `_NDM_` |
| ipset | только `QWDTT_*` | — | `ipset list -name` |
| Веб-порт | `8787` | настройка в settings; не `3333` | `ss` / `/proc/net/tcp` |
| Bind Web UI / API | адреса `br0` и (опционально) `br1`, плюс `127.0.0.1` | не `0.0.0.0` и не адрес `eth3` по умолчанию | список адресов интерфейсов |

Рекомендуемые приоритеты внутри диапазона (если свободны):

| Priority | Правило |
|---|---|
| 25110 | трафик **от** `qwdtt0` и к адресам роутера (`br0`/`br1`) → `main` / `local` (защита управления) |
| 25120 | пакеты к endpoint-набору (VPS, текущие IP TURN) → таблица `main` (выход в WAN) |
| 25140 | `fwmark 0x5144` → таблица `25180` |
| 25150 | источники из ipset `QWDTT_SRC_VPN` с `iif br0`/`iif br1` → `25180` |
| 25160 | в режиме «VPN по умолчанию»: `iif br0`/`iif br1` → `25180`, но после более узких DIRECT-правил |

Точные номера записываются в `state/network.json` и при остановке снимаются по этому файлу, а не «все правила с lookup 25180 вслепую», если таблица была переназначена в запасной слот.

## 6. Размещение на диске (только `/opt`)

Перед копированием файлов установщик проверяет:

- `/opt` смонтирован и указывает на ожидаемый том (на эталоне `/dev/sda1`);
- свободно не менее **32 МиБ** (бинарник ≈15 МиБ + запас на логи/бэкапы; порог можно поднять в settings);
- существуют или могут быть созданы каталоги ниже;
- корневой `/` не используется как целевой префикс.

```
/opt/sbin/qwdtt-router                 # статический бинарник
/opt/etc/init.d/S99qwdtt-router        # автозапуск Entware
/opt/etc/ndm/netfilter.d/100-qwdtt-router.sh
/opt/etc/qwdtt-router/
    settings.json                      # 0640, без секретов
    secrets.json                       # 0600: пароль UI, ключи
    profiles.json                      # 0600: профили (секреты внутри)
    servers.json                       # 0600
    subscriptions.json                 # 0600 (URL может нести токен)
    devices.json                       # 0640
    routing.json                       # 0640
    dns.json                           # 0640
    state/
        network.json                   # фактически занятые table/mark/rules
        connection.json                # машина состояний, last error
        endpoint-ips.json              # актуальные IP VPS/TURN
    backups/                           # ротация атомарных снимков
    logs/
        app.log
        audit.log
    www/                               # статика отдельного Web UI
```

Логи ротируются по размеру (по умолчанию 2×1 МиБ). В `app.log` секреты маскируются тем же набором правил, что и в API.

### 6.1. Атомарная запись и бэкап

Каждый JSON пишется как `file.tmp.<pid>` в тот же каталог, `fsync`, затем `rename` на целевое имя (тот же filesystem `/opt`). После успешной записи предыдущая версия копируется в `backups/<name>.<utc>.json` (хранятся последние N=10). Повреждённый файл при старте заменяется последним валидным бэкапом, событие пишется в audit.

Секреты: `secrets.json` и любые поля `password` / `pass` / `hashes` / `cookies` только в файлах `0600`, владелец root (процесс стартует из init Entware с правами, достаточными для TUN и iptables). Web UI никогда не получает эти поля в открытом виде (см. [`API.md`](API.md), маскирование).

База данных (SQLite и т.п.) на Этапе 1–2 не используется.

## 7. Модель конфигурации

Логические сущности (разнесены по файлам §6, чтобы частичные обновления не переписывали секреты вхолостую):

**settings** — режим туннеля по умолчанию (`raw` | `wireguard`, для KN-1913 рекомендуемый default `raw`), автозапуск, интерфейсы LAN/WAN (`br0`, `br1`, `eth3`), имя TUN, bind и порт Web UI, Kill Switch вкл/выкл, глобальный routing mode, параметры backoff, устройство `device_id` (стабильный, хранится в secrets/settings и используется в `GETCONF` / `GETCONF_RAW` / `AUTH`), лимиты логов, workers по умолчанию.

**profile** — именованный набор для подключения: отображаемое имя, список `serverId` или встроенные поля peer, выбранный активный сервер, `mode` (`raw` | `wireguard` | `inherit`), `workers` (если задан — целое > 0; клиенты qWDTT-linux требуют кратность 9, это нужно валидировать и предупреждать), `no_dtls`, `turn_tcp`, `obfs`, `captcha_mode`, `vk_auth`, DNS-подсказка профиля, флаг `enabled`, происхождение (`manual` | `link` | `subscription`), `subscriptionId` если пришёл из подписки, timestamps.

**server** — `host` (имя или IP), порты (DTLS / RAW / listen, WG-порт сервера хранится справочно и клиенту для датапафа не обязан), `password`, `hashes[]` (нормализованные call-hash, до 4, как в исследованных нормализаторах), `device_id` override, `publicName`. Один профиль может иметь несколько серверов; **активный** помечается явно.

**subscription** — URL, имя, `lastFetch`, метаданные трафика (`trafficUsedMb`, `trafficLimitMb`, `description`, `updatedAt`, `version`), список порождённых profile id. Запрос обновления идёт с `User-Agent: qWDTT-Subscription/1.0`. Обновление **заменяет** профили этой подписки (поведение как в qWDTT-linux), не трогая ручные.

**device** — запись LAN: `id`, `name`, `mac`, `ipv4[]`, `ipv6[]`, `hostname`, `source` (`manual` | `neigh` | `dhcp-observed`), `interface` (`br0`/`br1`), `lastSeen`, комментарий. Автообнаружение не удаляет ручные записи.

**routing rule** — `id`, `name`, `enabled`, `priority` (меньше — раньше), `action` (`vpn` | `direct`), селектор, `comment`, `updatedAt`. Селекторы: `deviceId`, MAC, IPv4, IPv6 (если появится в датапафе), CIDR, домен, список доменов, протокол/порт (где поддержит идемпотентный iptables-матч). Глобальный режим: `vpn-default` | `direct-default` | `exceptions-only`.

**dns** — политики для классов VPN и DIRECT, резолверы, списки доменов, флаг защиты от утечек, поведение IPv4/IPv6.

Импорт профилей — **только** подтверждённые форматы из исследования:

- `wdtt://host:dtlsPort:wgPort:listenPort:password:hash1,hash2…[#name]`
- `qwdtt://config?peer=…&pass=…&hashes=…&workers=…&port=…&name=…` (и близкие ключи `password`, `vkHashes`, как в парсере code2fingers)
- `wdtt://` + Base64(JSON) панели WDTT (`sharelink.Decode`)
- JSON-подписка `{subscriptionName, profiles|servers:[…]}` , в том числе Base64, как отдаёт LucX приложению с UA `qWDTT-Subscription/1.0`

Ссылка `https://vk.com/call/join/…` — это носитель hash, не адрес сервера: её можно добавить в список hash уже существующего сервера, но нельзя импортировать как профиль «сам по себе». Неподтверждённые схемы (`csqtt://` и прочие) отклоняются с ошибкой валидации.

## 8. Модули

### 8.1. `core-adapter`

Единственная точка контакта с протоколом qWDTT. На Этапе 2 в адаптер переносится (GPL, атрибуция) клиентское ядро SpaceNeuroX / code2fingers: TURN/STUN (pion), DTLS, GETCONF/GETCONF_RAW/AUTH, WRAP-v1, captcha/VK credentials, создание TUN.

Контракт:

- `Start(ctx, profile, mode)` / `Stop(ctx)` / `ReloadEndpoints(ctx)`
- `Status()` — жив ли core, выбранный mode, назначенный TUN IP/MTU/DNS из `RAWCONF` или WG-конфига, последняя ошибка протокола (`DENIED:*`, `NOCONF`, таймаут)
- `Stats()` — счётчики, которые отдаёт сам core (байты сессий, если есть) плюс готовность читать `/sys/class/net/qwdtt0/statistics/*`
- `Logs()` — поток событий core (уже после маскирования)

Режимы туннеля:

| Режим | Когда | Как на KN-1913 |
|---|---|---|
| **RAW-IP** (default) | Рекомендуется для Linux 4.9 | Нативный TUN (`unix.Open("/dev/net/tun")`, `TUNSETIFF`, `IFF_TUN\|IFF_NO_PI`), запрос `GETCONF_RAW` → `RAWCONF:ip\|dns\|mtu`. В исследованном OpenWrt-клиенте адрес IPv4, маска `/16`, MTU из ответа (проверка 576–9000). Штатного IPv6 в этом RAW-пути нет — см. §15. |
| **WireGuard** | Если профиль/settings явно просят `wireguard` | На KN-1913 **нет** расчёта на модуль ядра WG. Используется **userspace** (`golang.zx2c4.com/wireguard` в процессе, тот же TUN). Конфиг приходит как текст WG через `GETCONF`. `kmod-wireguard` не требуется и не ожидается. |

Одновременно активен один режим и один интерфейс `qwdtt0`. Смена режима — через STOPPING → новый Start, не «два TUN сразу».

Адаптер **не** ставит default route, **не** вызывает nftables, **не** ходит в D-Bus/systemd (это зависимости qWDTT-linux, несовместимые с требованием ядра ≥ 4.14 и с Entware). Маршруты и firewall остаются в routing-engine / firewall-manager.

`device_id` стабилен на устройстве (файл в `/opt/etc/qwdtt-router/`). Смена без нужды даст `DENIED:device_mismatch`.

### 8.2. `profile-manager`

CRUD профилей и серверов, импорт ссылок и подписок, валидация, выбор активного сервера, бэкап при каждом изменении, выдача core-adapter **уже разобранной** структуры (без сырого URI в датапафе).

Правила:

- несколько серверов на профиль, один `activeServerId`;
- профили из подписки помечаются read-replace: ручное редактирование либо отвязывает их от подписки (с подтверждением в API), либо запрещено — выбранная политика фиксируется в settings (`subscriptionOverride=detach`);
- пароль и hashes при чтении через API маскируются;
- удаление активного профиля, с которым идёт CONNECTED/RECONNECTING, отклоняется, пока соединение не остановят;
- импорт неизвестного формата — `400 validation_error`, без частичной записи.

Обновление подписки: HTTPS GET, `User-Agent: qWDTT-Subscription/1.0`, разбор JSON/Base64 JSON. Если у peer сменился IP (DNS или новый host в выдаче), модуль уведомляет routing-engine, чтобы набор endpoint-bypass обновился **до** применения новых маршрутов (защита от рекурсии, §12).

### 8.3. `connection-manager`

Явная машина состояний. Любой переход логируется в audit (без секретов).

```mermaid
stateDiagram-v2
    [*] --> STOPPED
    STOPPED --> STARTING: connect / автозапуск
    STARTING --> CONNECTED: TUN up, health OK
    STARTING --> ERROR: фатальная ошибка (DENIED, нет TUN, заняты все слоты)
    STARTING --> STOPPING: disconnect
    CONNECTED --> DEGRADED: частичный сбой (нет RX, один из hash мёртв, DNS деградировал)
    CONNECTED --> RECONNECTING: падение core / пропал TUN / health fail
    DEGRADED --> CONNECTED: восстановление
    DEGRADED --> RECONNECTING: деградация устойчива до порога
    DEGRADED --> STOPPING: disconnect
    RECONNECTING --> CONNECTED: успех
    RECONNECTING --> RECONNECTING: backoff, следующая попытка
    RECONNECTING --> ERROR: исчерпан лимит / FATAL_AUTH
    RECONNECTING --> STOPPING: disconnect
    ERROR --> STOPPED: сброс после очистки
    ERROR --> STARTING: явный connect
    STOPPING --> STOPPED: свои правила и TUN сняты
    STOPPED --> [*]
```

Поведение:

- **STARTING:** резерв ресурсов (§5) → запись `state/network.json` → firewall «каркас» (ещё без принудительного Kill Switch на LAN, но уже endpoint-bypass) → запуск core → назначение адреса TUN → правила routing/DNS → health-check. Любой сбой вызывает откат уже сделанных шагов в обратном порядке.
- **CONNECTED:** периодический health-check (доступность endpoint через WAN, счётчики RX TUN за окно, опционально пробный ping назначенного GW/DNS из RAWCONF через `qwdtt0`).
- **DEGRADED:** соединение живо, но качество ниже порога; маршруты не сносятся, UI показывает предупреждение.
- **RECONNECTING:** exponential backoff (например 1s, 2s, 5s, 15s, 30s, max 60s, с jitter), сохранённые профили/правила не переписываются; при каждой попытке проверяется, что table/mark всё ещё наши.
- **STOPPING / ERROR:** снять только свои rules/chains/ipset/TUN, восстановить DNS-артефакты клиента, не трогая штатный DNS Keenetic. `FATAL_AUTH` (`wrong_password`, `expired`, `device_mismatch`) **не** крутится бесконечно — переход в ERROR с понятным сообщением.
- Автозапуск: если settings.autostart и есть активный профиль — STARTING после готовности `/opt` и `br0`/`eth3`. Ждать появление WAN, не меняя чужие маршруты.

Безопасное завершение по SIGTERM/SIGTERM от `S99qwdtt-router stop` — тот же путь STOPPING.

### 8.4. `routing-engine`

Policy-based routing **поверх** уже поднятого TUN, без рестарта core, когда меняются только селекторы LAN.

Глобальные режимы:

- `vpn-default` — трафик с `br0`/`br1` в таблицу `25180`, кроме DIRECT и системных исключений;
- `direct-default` — в TUN только то, что явно `vpn`;
- `exceptions-only` — синоним жёсткого allow-list VPN (удобный алиас для UI).

Селекторы (в порядке применения — по `priority`, затем по специфичности: адрес / MAC / device / CIDR / домен / порт):

- устройство из `devices.json` (и его текущие IP+MAC);
- MAC, IPv4, CIDR;
- IPv6 — в модели данных и API есть, на KN-1913 в RAW-режиме **не применяется**, пока core не получит рабочий IPv6-датапаф (в исследованном RAW-клиенте адрес только IPv4);
- домен и список доменов → ipset, который наполняет dns-manager;
- протокол/порт (tcp/udp + порт или диапазон) — `-p`/`--dport` в своих цепочках, если правило включено; ограничения: не всё можно выразить одним ipset, правило живёт в `QWDTT_FWD`/`QWDTT_PRE`.

Действия: `vpn` (mark `0x5144` и/или попадание в `QWDTT_SRC_VPN`) или `direct` (`QWDTT_SRC_DIRECT`, возврат в `main`).

Горячее применение: пересчёт ipset и точечная замена правил внутри `QWDTT_*`, без `iptables -F` всей таблицы и без рестарта core. Если правило ссылается на неизвестный device id — оно disabled с ошибкой валидации.

Обнаружение устройств:

- периодический `ip neigh show dev br0` / `dev br1`;
- наблюдаемые DHCP/ARP (если доступен читаемый lease-источник на конкретной прошивке — подключается как опциональный provider, путь **не зашивается** как факт, пока не подтверждён на Этапе 2 на KN-1913);
- ручное добавление через API/UI.

Ручные записи не перетираются автообнаружением. Сопоставление в первую очередь по MAC, затем по IP.

### 8.5. `dns-manager`

Задачи: резолв доменов для routing-правил, политика DNS для классов VPN/DIRECT, отсутствие утечки DNS VPN-устройств в «не ту» сторону, **полное снятие своих артефактов при остановке** так, чтобы штатный DNS Keenetic (резолвер на `192.168.10.1` / `10.1.30.1`) продолжил работать как до установки клиента.

На Keenetic:

- свои ipset и, при необходимости, отдельный небольшой форвардер процесса **только** для клиентов, которых правила отправили в VPN, либо redirect DNS этих клиентов в свой порт на адресе LAN, реализованный цепочкой `QWDTT_PRE` (не правка системных файлов вне `/opt`);
- DIRECT-устройства продолжают пользоваться штатным DNS роутера;
- набор endpoint-имён (если peer задан hostname) резолвится **через WAN / системный резолвер роутера**, результат пишется в `QWDTT_ENDPOINT` и `state/endpoint-ips.json`.

Доменные правила:

- резолв A (и AAAA, если IPv6-правила когда-либо включат);
- следование CNAME до A, с учётом CDN (много IP на одно имя) — в ipset кладутся все полученные адреса;
- учёт TTL: запись обновляется не реже TTL, но не чаще минимального интервала (например 30 с), и не живёт дольше max TTL cap (например 1 ч) без повторного резолва;
- устаревшие IP удаляются из ipset, если их больше нет ни в одном живом ответе.

**Ограничения (нужно честно показывать в UI):**

- Если устройство использует **DoH/DoT/QUIC DNS** в обход резолвера роутера, dns-manager **не увидит** имена и не наполнит ipset. Доменные правила для таких устройств не работают; пользователь должен использовать IP/CIDR/MAC или отключить DoH на устройстве.
- Внешний DNS «мимо» роутера (вручную прописанный 8.8.8.8 на клиенте) тоже обходит доменные правила, если нет принудительного redirect. Принудительный redirect DNS для класса VPN — опция settings (`dnsLeakProtect`), по умолчанию включается только для источников `QWDTT_SRC_VPN`, не для всей LAN и не для адресов самого роутера.
- RAWCONF может прислать DNS-сервер для туннеля; он используется как резолвер **внутри** VPN-класса, не как замена DNS Keenetic для DIRECT и не как DNS самого роутера.

### 8.6. `firewall-manager`

Единственный модуль, которому разрешено вызывать iptables/ipset и писать хук NDMS.

**Идемпотентность:** каждый apply строит целевой набор своих правил и сходится к нему (добавить недостающее, удалить лишнее **только** в `QWDTT_*` и своих ipset). Никаких `-F` чужих цепочек.

**Точки входа в системные таблицы** — одна-две стыковочные правила, опознаваемые комментарием и самим именем chain, например:

```
iptables -t filter -C FORWARD -j QWDTT_FWD   || iptables -t filter -I FORWARD 1 -j QWDTT_FWD
iptables -t nat    -C POSTROUTING -j QWDTT_POST || ...
iptables -t nat    -C PREROUTING  -j QWDTT_PRE  || ...
iptables -t mangle -C PREROUTING  -j QWDTT_MAN  || ...
```

Внутрь `_NDM_*` и `HRNEO_CONNMARK` вставки **запрещены**. Стыковка — только к стандартным `FORWARD`/`PREROUTING`/`POSTROUTING`/`INPUT`/`OUTPUT` и только jump в `QWDTT_*`.

Предлагаемые цепочки и наборы:

| Объект | Назначение |
|---|---|
| `QWDTT_FWD` | FORWARD: VPN LAN↔TUN, DIRECT не трогаем, анти-утечки |
| `QWDTT_IN` / `QWDTT_OUT` | INPUT/OUTPUT роутера: не фильтровать управление; не пускать форвардинг «от роутера в TUN» для TURN |
| `QWDTT_PRE` | nat PREROUTING: опциональный redirect DNS для VPN-класса |
| `QWDTT_POST` | nat POSTROUTING: MASQUERADE **источников LAN в `qwdtt0`**, не подменять NAT всего `eth3` |
| `QWDTT_MAN` | mangle: mark `0x5144`, TCPMSS clamp для трафика в/из `qwdtt0` (классический `TCPMSS --clamp-mss-to-pmtu`, доступен на 4.9; не путать с требованием qWDTT-linux «ядро ≥ 4.14») |
| `QWDTT_KS` | опциональный Kill Switch (см. §13) |
| ipset `QWDTT_ENDPOINT` | IP VPS + текущие TURN — всегда DIRECT/WAN |
| ipset `QWDTT_SRC_VPN` / `QWDTT_SRC_DIRECT` | источники LAN |
| ipset `QWDTT_DST_VPN` / `QWDTT_DST_DIRECT` | назначения по доменным/CIDR-правилам |
| ipset `QWDTT_ADMIN` | адреса роутера (`192.168.10.1`, `10.1.30.1`, `127.0.0.1`) и сети управления |

Хук `/opt/etc/ndm/netfilter.d/100-qwdtt-router.sh` срабатывает, когда NDMS пересобирает свои таблицы. Хук **ничего не flush'ит**. Он вызывает бинарник `qwdtt-router firewall-reapply` (или эквивалент), который заново вставляет только стыковочные jump и содержимое `QWDTT_*`, если процесс в CONNECTED/DEGRADED/RECONNECTING и pid жив. Если клиент остановлен — хук выходит 0, ничего не создавая. Скрипт игнорирует `ip6tables` до появления IPv6-датапафа (как делал хук-образец Entware для своего пакета — идея, не копия).

Бэкап: перед первым apply сохраняется список имён своих объектов (не дамп всей iptables). Rollback читает `state/network.json`.

### 8.7. `statistics`

Только измеримые величины:

- состояние машины и причина последнего перехода;
- активный профиль / сервер / mode / TUN IP / MTU;
- uptime текущего CONNECTED (и суммарный с момента старта процесса);
- RX/TX байты и пакеты с `qwdtt0` (`/sys/class/net/qwdtt0/statistics`);
- мгновенная скорость — производная за скользящее окно 5–10 с;
- счётчики core, если адаптер их отдаёт;
- число реконнектов, время последнего, последняя ошибка (уже маскированная);
- health: доступность endpoint по WAN, возраст последнего RX.

Никаких «примерно 80% качества» без измерения.

### 8.8. Интерфейсы: отдельный Web UI

На Keenetic — **отдельный локальный веб-интерфейс**, раздаваемый тем же процессом (`/opt/etc/qwdtt-router/www` + `/api/v1`). Он **не** встраивается в веб Keenetic и **не** маскируется под «пункт меню прошивки». В UI явная подпись вроде «qWDTT Router Client» и адрес `http://192.168.10.1:8787/`.

Страницы: Dashboard, Profiles, Servers, Devices, Routing, DNS, Logs, Settings. Адаптивная вёрстка (телефон/десктоп). Все мутации — только через `/api/v1` с сессией и CSRF (см. [`API.md`](API.md)).

CLI/init: `start|stop|restart|status` без обхода машины состояний.

## 9. Сетевая схема Keenetic KN-1913

```mermaid
flowchart LR
  subgraph lan [LAN]
    H1["Устройства br0<br/>192.168.10.0/24"]
    H2["Устройства br1<br/>10.1.30.0/24"]
  end
  subgraph router [KN-1913]
    BR0[br0 192.168.10.1]
    BR1[br1 10.1.30.1]
    FW["QWDTT_* + ipset<br/>mark 0x5144"]
    TBL["table 25180<br/>default dev qwdtt0"]
    TUN["qwdtt0 TUN"]
    MAIN["table main<br/>default via WAN"]
    ETH3[eth3 WAN]
  end
  subgraph path [Внешняя сеть]
    TURN["VK TURN"]
    VPS["qWDTT VPS"]
  end

  H1 --> BR0
  H2 --> BR1
  BR0 --> FW
  BR1 --> FW
  FW -->|"VPN-класс"| TBL --> TUN --> VPS
  FW -->|"DIRECT, admin,<br/>endpoint"| MAIN --> ETH3
  TUN -.->|вложения через TURN| TURN -.-> VPS
  ETH3 -->|"сессии роутера:<br/>TURN, GETCONF, Web UI исходящий"| TURN
  ETH3 --> VPS
```

Ключевые свойства:

1. Default route `main` по-прежнему указывает на WAN (`eth3`). Клиент его не заменяет и не `ip route delete default`.
2. Таблица `25180` содержит `default dev qwdtt0` (и адрес/связность TUN). В неё попадают только пакеты, отобранные `ip rule` (mark или `iif br0/br1` + ipset).
3. Трафик **самого роутера** (получение VK credentials, DTLS/TURN, резолв endpoint, обновление подписок) идёт из local/main в `eth3`, не в TUN. Это то же правило, что в README SpaceNeuroX: иначе сессии TURN зацикливаются.
4. MASQUERADE — только для форварда LAN→`qwdtt0`, не «MASQUERADE -o eth3» для всего мира.
5. Админ-доступ: пакеты на `192.168.10.1`, `10.1.30.1`, SSH, порт `8787`, DNS/DHCP роутера всегда DIRECT и не режутся Kill Switch.

Пример логики правил (иллюстрация, не готовый скрипт Этапа 1):

```
# таблица клиента
ip route replace default dev qwdtt0 table 25180

# управление и endpoint никогда не смотрят в TUN
ip rule add to 192.168.10.0/24 priority 25110 lookup main
ip rule add to 10.1.30.0/24     priority 25110 lookup main
ip rule add to <endpoint-ip>    priority 25120 lookup main

# отобранный LAN
ip rule add fwmark 0x5144 table 25180 priority 25140
```

TCPMSS clamp в `QWDTT_MAN` для `-o qwdtt0` / `-i qwdtt0`, потому что RAW MTU обычно ниже физического (в OpenWrt-клиенте MTU приходит в `RAWCONF`, в WDTT-OpenWRT часто фигурирует 1240 как настройка UI — для нашего клиента источником истины является ответ сервера, а не магическое число).

## 10. Протокол (кратко, только факты исследования)

Датапаф и управление описываются в RESEARCH.md §4. Для архитектуры важно:

- управление: `GETCONF`, `GETCONF_RAW`, `AUTH` по DTLS (типичный порт 56000) или direct/raw;
- отказ: `DENIED:wrong_password|expired|device_mismatch`;
- RAW: `RAWCONF:ip|dns|mtu`;
- ключ обёртки `WDTT-WRAP-v1` = HKDF-SHA256(password, salt=`WDTT-WRAP-v1`, info=`rtp-obfs/chacha20poly1305`), RTP-подобный кадр, ChaCha20-Poly1305;
- транспорт полезной нагрузки — VK TURN (pion); QUIC не является туннелем;
- sing-box / Xray / tun2socks в клиентском датапафе не используются.

core-adapter на Этапе 2 переносит эту реализацию из GPL-клиентов, не «изобретая» кадры заново.

## 11. Состав iptables/ipset (сводка)

Все имена — только свои. Псевдосостав после успешного STARTING:

```
filter:
  FORWARD -j QWDTT_FWD          # стыковка, одна
  INPUT   -j QWDTT_IN
  QWDTT_FWD: ACCEPT RELATED,ESTABLISHED через qwdtt0
             ACCEPT iif br0/br1 + src VPN + oif qwdtt0
             (опц. KS: DROP iif br0/br1 + src VPN + не ADMIN + не ENDPOINT + oif eth3)
  QWDTT_IN:  ACCEPT dpt 8787 на адреса LAN; не трогать SSH/веб Keenetic

nat:
  PREROUTING  -j QWDTT_PRE      # опц. redirect DNS VPN-класса на локальный форвардер
  POSTROUTING -j QWDTT_POST     # MASQUERADE oif qwdtt0

mangle:
  PREROUTING/FORWARD -j QWDTT_MAN
  QWDTT_MAN: MARK src/dst по ipset; TCPMSS clamp на qwdtt0
```

Применение — транзакция: резерв → apply → проверка (`ip link show qwdtt0`, `ip rule`, наличие цепочек) → commit state. Сбой — rollback в обратном порядке.

## 12. Защита от рекурсивной маршрутизации

Без этих правил TUN поглощает пакеты к VPS/TURN, и сессия умирает.

1. **Endpoint bypass.** В `QWDTT_ENDPOINT` и в `ip rule priority 25120 lookup main` входят: IP/peer из профиля (резолв hostname через WAN), порт не обязателен в ip rule (фильтрация по IP достаточна), плюс **текущие** IP TURN, которые сообщает core-adapter по мере работы. Пакеты к ним не маркируются в VPN.
2. **Резолв endpoint только в обход TUN.** Любой DNS для peer/TURN использует сокет, привязанный к WAN или идущий через `main`.
3. **Смена IP при обновлении подписки или DNS TTL.** Новый набор считается, применяется **добавление** новых IP в ipset/rule, затем удаление устаревших. Никогда не очищать `QWDTT_ENDPOINT` «в ноль» на живом соединении.
4. **Проверка доступности.** Health-check пингует/открывает endpoint через WAN. Если endpoint внезапно резолвится в адрес из сети TUN или в RFC1918 без явной настройки — STARTING/RECONNECTING прерывается с ошибкой.
5. **Роутер не использует таблицу 25180 как default для себя.** Нет `ip rule iif lo lookup 25180` и нет mark на OUTPUT к TURN.

## 13. Kill Switch (опционально, выключен по умолчанию)

Цель: VPN-класс не «утекаёт» в `eth3`, если TUN упал. Не цель: отрезать всю квартиру или администратора.

Разрешено всегда:

- трафик к адресам роутера и с роутера в LAN;
- SSH, веб Keenetic, порт Web UI `8787`;
- DHCP/DNS штатного резолвера для DIRECT и для самого роутера;
- пакеты к `QWDTT_ENDPOINT` (чтобы реконнект был возможен);
- уже установленные сессии администратора.

При включённом KS и состоянии CONNECTED/DEGRADED/RECONNECTING: для источников `QWDTT_SRC_VPN` (и в режиме vpn-default — для LAN, кроме DIRECT/ADMIN) запрещён forward в `eth3`. Если core упал и идёт RECONNECTING, KS продолжает держать этот запрет, пока пользователь не сделает disconnect или KS не выключен.

KS **не** включается автоматически на этапе STARTING до появления TUN+endpoint set — иначе можно оборвать получение credentials. Порядок: endpoint set → каркас firewall → core start → KS arm.

## 14. Init и жизненный цикл процесса

`/opt/etc/init.d/S99qwdtt-router` (отличное имя от `S99qwdtt`): start/stop/restart/status, pidfile на `/opt/var/run/qwdtt-router.pid`. Stop отправляет SIGTERM и ждёт STOPPED, затем SIGKILL по таймауту только своего pid.

После reboot: дождаться `/opt`, `/dev/net/tun`, `br0`, появления адреса WAN, затем автозапуск при settings.autostart.

Обновление IPK не пишет в `/`, сохраняет `/opt/etc/qwdtt-router/**` как conffile, не удаляет профили.

## 15. Ограничения и риски (Keenetic)

| Тема | Статус |
|---|---|
| Linux 4.9 | TUN/iptables/ip rule/ipset/TCPMSS — расчётные. Runtime Go 1.26/1.27 на 4.9 проверяется на Этапе 2 (в Этапе 0 была только кросс-сборка). |
| Нет kernel WireGuard | WG только userspace; default — RAW. |
| IPv6 | В модели и API есть; в RAW-датапафе исследованного клиента — нет. Правила IPv6 на KN-1913 не применяются, пока это не подтверждено. |
| DoH/DoT | Доменные правила не действуют (честное предупреждение в UI). |
| Размер бинарника ≈13–15 МиБ и CPU captcha/TURN на softfloat MIPS | Допустимо при Entware на 1.1 ГиБ; `workers` по умолчанию 9, не раздувать без нужды. 32-bit: сохранить выравнивание atomics (фикс SpaceNeuroX v1.0.2). |
| Совместимость форматов ссылок панелей | Парсим только подтверждённые; общий корпус ссылок — тесты Этапа 2. |
| ipset в прошивке | Предполагается доступный `ipset` (или пакет Entware). Если бинарника нет — доменные правила отключаются с явной ошибкой, IP/MAC/CIDR продолжают работать. Проверка на Этапе 2. |
| Чужие mark/table | Жёсткий отказ, если свободных слотов нет; никогда не перехватывать `t2s1` / `_NDM_*`. |

## 16. OpenWrt 24.10 / 25.12 — отложенный адаптер

Тот же контракт модулей (`Platform`: создание TUN, правило маршрута, firewall, DNS hook, service). Иная реализация:

- `procd` вместо `S99`;
- `fw4` / nftables и nft sets вместо iptables/ipset (не fw3);
- UCI для части service-настроек (не секретов) — опционально;
- LAN по умолчанию `br-lan`, не `br0`;
- таблица маршрутов может быть той же идеологии (свой номер + проверка занятости); в upstream OpenWrt-клиентах встречалась `51820` — на этапе портирования сверить конфликты с другими VPN;
- LuCI-приложение позже: только ограниченный RPC/HTTP к `/api/v1`, **без** произвольных shell-команд из браузера;
- kernel WireGuard на 24.10/25.12 **можно** использовать как альтернативу userspace, если модуль действительно есть; RAW остаётся обязательным режимом.

Эта работа начинается после запуска на KeeneticOS и в Этапе 1 не реализуется.

## 17. Матрица сборок (закладывается сразу)

Все с `CGO_ENABLED=0`, без CGO и без привязки к glibc/musl.

| Цель | GOARCH | Флаги | Пакет |
|---|---|---|---|
| Keenetic KN-1913 / mipsel Entware | `mipsle` | `GOMIPS=softfloat` | IPK `mipsel-3.4-kn` |
| Keenetic ARMv7 | `arm` | `GOARM=7` | IPK `armv7-3.2-kn` |
| Keenetic AArch64 | `arm64` | — | IPK `aarch64-3.10-kn` |
| OpenWrt (позже) | `mipsle`, `mips`, `arm`, `arm64` | softfloat на MIPS | пакеты 24.10/25.12 |

Имена пакетов и init — `qwdtt-router`, чтобы не конфликтовать с `qwdtt` SemerDevLab.

## 18. Что будет на Этапе 2

Прототип на Linux (сначала, при необходимости, не на самом роутере) и сразу кросс-сборка mipsle: каркас процесса, JSON store, парсеры URI/подписок, машина состояний, подключение GPL core (RAW default), заготовка iptables-адаптера под контракт §11, черновой `/api/v1` без полного UI. Проверка на KN-1913 — как только появится доступ: TUN, нетронутые `_NDM_*`/`t2s1`, прямой WAN для endpoint, откат правил.
