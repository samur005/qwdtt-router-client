# Этап 0. Исследование исходников qWDTT / WDTT

Дата исследования: 30 ноября 2026, вечер (Europe/Amsterdam, UTC+1).  
Метод: только факты из публичных репозиториев (shallow clone `--depth 1`, кроме специально отмеченных локальных копий) и проверка тулчейна на машине разработки. Ничего не додумано «по аналогии», если это не подтверждено файлом или коммитом.

Репозиторий проекта: <https://github.com/samur005/qwdtt-router-client>.

## 1. Краткий вывод

1. Протокол qWDTT — это развитие WDTT: клиент получает конфигурацию (`GETCONF` / `GETCONF_RAW`) по **DTLS** (или в raw/direct-режиме по UDP с RTP-обфускацией), а полезную нагрузку гоняет через **TURN-серверы VK** (pion/turn + pion/dtls). Общий пароль задаёт доступ и ключ обёртки `WDTT-WRAP-v1` (HKDF-SHA256 → ChaCha20-Poly1305). Туннель на роутере — **нативный TUN** (`/dev/net/tun`, `TUNSETIFF`, `IFF_TUN|IFF_NO_PI`) либо userspace WireGuard; sing-box / Xray / tun2socks в клиентском датапафе не используются.
2. Готовый **роутерный клиент** уже существует для OpenWrt: [SpaceNeuroX/qwdtt-openwrt](https://github.com/SpaceNeuroX/qwdtt-openwrt) `v1.0.2` (только RAW-IP) и более полный форк [code2fingers/qwdtt-openwrt](https://github.com/code2fingers/qwdtt-openwrt) `v1.3.0` (RAW + WireGuard, LuCI, feed). Оба — GNU GPL-3.0, статическая сборка `CGO_ENABLED=0`.
3. Для Keenetic Entware есть [SemerDevLab/qWDTT_Server_Keenetic](https://github.com/SemerDevLab/qWDTT_Server_Keenetic) с IPK под `mipsel-3.4`, `armv7-3.2`, `aarch64-3.10`. Это в первую очередь **сервер**. Клиентский режим описан в `QWDTT_PORTING.md`, но **не реализован**: `startClient()` возвращает `client transport backend is not configured`, а `Start()` всегда вызывает `startServer()`. У репозитория нет файла `LICENSE` и GitHub не указывает лицензию.
4. Десктопный CLI [segmenko/qWDTT-linux](https://github.com/segmenko/qWDTT-linux) (ранее `Gerasti/qWDTT-linux`) `v1.1.9` полезен как справочник URI, подписок и режимов, но сам документирует требование **ядра ≥ 4.14** и опирается на `nftables`, D-Bus и systemd. Для KN-1913 (Linux 4.9, iptables, Entware) его нельзя брать за основу как есть.
5. На этой машине успешно кросс-собирается клиент SpaceNeuroX/qwdtt-openwrt: статические ELF `mipsle`+softfloat (15 МиБ), `arm`/`GOARM=7` (14 МиБ), `arm64` (13 МиБ). Кросс-компиляторов gcc под MIPS/ARM, `make`, `cmake`, `docker` и `musl-gcc` в системе нет; для статического Go-клиента они не обязательны.

Главный пробел, который должен закрыть этот проект: **рабочий клиент (не сервер) для KeeneticOS/Entware на ядре 4.9**, плюс унификация с OpenWrt.

## 2. Источники и зафиксированные ревизии

Все клоны лежат вне этого репозитория (`/workspace/qwdtt-research/`, в git не входят). Время коммитов ниже приведено как в `git log` (со своим смещением) и дополнительно в Europe/Amsterdam.

| Репозиторий | Назначение | Коммит (shallow HEAD) | Тег / примечание |
|---|---|---|---|
| [samur005/wdtt](https://github.com/samur005/wdtt) | Форк сервера+панели WDTT | [`ef697994bc7ac650b81623484933d930c5cd766b`](https://github.com/samur005/wdtt/commit/ef697994bc7ac650b81623484933d930c5cd766b) (2026-08-12 10:24 +0600 → 06:24 Amsterdam) | Совпадает с HEAD [ildarmaga/wdtt](https://github.com/ildarmaga/wdtt) |
| [samur005/WDTT-OpenWRT](https://github.com/samur005/WDTT-OpenWRT) | OpenWrt-клиент WDTT (Cudy TR3000 / arm64) | [`96fb9629f84db0c1c2b52079fbaf8120165cb6fd`](https://github.com/samur005/WDTT-OpenWRT/commit/96fb9629f84db0c1c2b52079fbaf8120165cb6fd) (2026-09-25 06:16 UTC → 08:16 Amsterdam) | Отслеживает [cWDTT/WDTT-OpenWRT](https://github.com/cWDTT/WDTT-OpenWRT); в `bin/` только `wdttd-linux-arm64` |
| [samur005/lucx-ui-samur005](https://github.com/samur005/lucx-ui-samur005) | Панель LucX: sidecar и подписки qWDTT | [`cf7809626b0d7670330b48640b51817b1c77ebb3`](https://github.com/samur005/lucx-ui-samur005/commit/cf7809626b0d7670330b48640b51817b1c77ebb3) (2026-12-01 00:50 +0300 → 2026-11-30 22:50 Amsterdam) | Upstream: [AlexeyLCP/lucx-ui](https://github.com/AlexeyLCP/lucx-ui) |
| [SpaceNeuroX/proxy-turn-vk-android](https://github.com/SpaceNeuroX/proxy-turn-vk-android) | Актуальный Android-клиент и сервер **qWDTT** | [`7345d56543fc6c071f799b40f8819c4d61dbc789`](https://github.com/SpaceNeuroX/proxy-turn-vk-android/commit/7345d56543fc6c071f799b40f8819c4d61dbc789) (2026-11-15 19:37 +0100 → 19:37 Amsterdam) | `v1.4.5`, GPL-3.0 |
| [amurcanov/proxy-turn-vk-android](https://github.com/amurcanov/proxy-turn-vk-android) | Исторический WDTT (архив) | [`7355598eae4a359d6874409f3437768f3548565b`](https://github.com/amurcanov/proxy-turn-vk-android/commit/7355598eae4a359d6874409f3437768f3548565b) (2026-10-20 06:27 +0300 → 05:27 Amsterdam) | README: проект архивирован, продолжение — [amurcanov/csqtt](https://github.com/amurcanov/csqtt) |
| [segmenko/qWDTT-linux](https://github.com/segmenko/qWDTT-linux) | Linux CLI-клиент (fork SpaceNeuroX) | [`292c1f47b9a339327021074765c8e3d88324eeef`](https://github.com/segmenko/qWDTT-linux/commit/292c1f47b9a339327021074765c8e3d88324eeef) (2026-11-30 20:55 +0300 → 18:55 Amsterdam) | `v1.1.9`; URL `Gerasti/qWDTT-linux` редиректит сюда |
| [SpaceNeuroX/qwdtt-openwrt](https://github.com/SpaceNeuroX/qwdtt-openwrt) | RAW-IP клиент для OpenWrt | [`1d350b54976ef933e906ebfb978a3d0f0cb1c2a3`](https://github.com/SpaceNeuroX/qwdtt-openwrt/commit/1d350b54976ef933e906ebfb978a3d0f0cb1c2a3) (2026-08-18 11:16 +0200 → 11:16 Amsterdam) | `v1.0.2`, «Fix atomic alignment on 32-bit routers» |
| [code2fingers/qwdtt-openwrt](https://github.com/code2fingers/qwdtt-openwrt) | Форк: RAW+WG, LuCI, feed | [`3296c0f1c9ae8b295fd3d61b10e23a9e40f254fa`](https://github.com/code2fingers/qwdtt-openwrt/commit/3296c0f1c9ae8b295fd3d61b10e23a9e40f254fa) (2026-10-27 18:29 +0300 → 17:29 Amsterdam) | `v1.3.0`; явно указывает SpaceNeuroX как исходный проект |
| [SemerDevLab/qWDTT_Server_Keenetic](https://github.com/SemerDevLab/qWDTT_Server_Keenetic) | Entware-пакет (сервер) для Keenetic | [`8ca758a269148494aba3dd654607598b1ef0e9a7`](https://github.com/SemerDevLab/qWDTT_Server_Keenetic/commit/8ca758a269148494aba3dd654607598b1ef0e9a7) (2026-10-28 02:33 +0300 → 01:33 Amsterdam) | Релиз `qwdtt_0.1.0-42` (2026-09-01); **лицензия на GitHub не указана** |

Другие репозитории `samur005`, в названии или описании которых есть qWDTT/WDTT/Keenetic/Entware (кроме только что созданного `qwdtt-router-client`): `lucx-ui-samur005`, `WDTT-OpenWRT`, `wdtt`. Дополнительно [samur005/3s-ui](https://github.com/samur005/3s-ui) содержит серверный API qWDTT (`api/qwdttApi.go` и связанные файлы) — это панель, не роутерный клиент.

## 3. Карта зависимостей и происхождения

```
amurcanov/proxy-turn-vk-android          (архив, GPL-3.0; исходный WDTT)
        │
        ├── SpaceNeuroX/proxy-turn-vk-android     qWDTT Android + server  v1.4.5
        │         ├── segmenko/qWDTT-linux        Linux CLI  v1.1.9
        │         ├── SpaceNeuroX/qwdtt-openwrt   OpenWrt RAW-IP клиент  v1.0.2
        │         │         └── code2fingers/qwdtt-openwrt   RAW+WG, LuCI  v1.3.0
        │         └── SemerDevLab/qWDTT_Server_Keenetic  Entware IPK, в основном сервер
        │
        ├── ildarmaga/wdtt  (== samur005/wdtt @ ef69799)  сервер + панель + wdtt://
        │         └── cWDTT/WDTT-OpenWRT  →  samur005/WDTT-OpenWRT  (OpenWrt WDTT, nftables)
        │
        └── luminescq/PWDTT / ildarmaga/pwdtt-client  (десктоп, не роутер)

LucX (AlexeyLCP/lucx-ui, форк samur005/lucx-ui-samur005)
    └── sidecar qwdtt-linux-amd64  = SpaceNeuroX server v1.4.4 + патч подсети
        + генерация qwdtt:// / wdtt:// и JSON-подписок для приложения
```

Язык всех существенных частей клиента и сервера — **Go** (1.25–1.26 в модулях клиентов, LucX — go 1.27.4). Android-обвязка qWDTT — Kotlin/Gradle + встроенный Go. Rust-кода протокола не найдено.

Ключевые Go-модули транспорта (повторяются в клиентах):

- `github.com/pion/dtls/v3`, `github.com/pion/turn/v5`, `github.com/pion/stun/v3`, `github.com/pion/transport/v4`
- `golang.org/x/crypto` (HKDF, ChaCha20-Poly1305)
- `golang.zx2c4.com/wireguard` (userspace WG / gVisor netstack в части сборок)
- `github.com/bogdanfinn/tls-client` + `fhttp` / `utls` — HTTP-клиент с отпечатком TLS для VK/captcha (не датапаф туннеля)
- опционально: `github.com/armon/go-socks5` или `github.com/things-go/go-socks5`, `github.com/google/nftables` (только qWDTT-linux)

## 4. Протокол: URI, авторизация, транспорт, туннель

### 4.1. Форматы ссылок

Зафиксированы несколько совместимых, но не тождественных форматов.

**A. Colon-формат `wdtt://` (legacy, каноничен для многих клиентов)**

```
wdtt://<host>:<dtlsPort>:<wgPort>:<listenPort>:<password>:<hash1,hash2,...>[#name]
```

Парсеры:

- `qWDTT-linux/url_parser.go` — `parseWdttURL()`: минимум 5 полей, имя после `#`, хеши через запятую в хвосте.
- `code2fingers/qwdtt-openwrt/client/link.go` — то же разбиение; порт WG на стороне сервера клиенту не нужен; предупреждение, если в ссылку попал admin-порт `56002`.
- `SemerDevLab/.../internal/qwdtt/link.go` — `LegacyLink()` / `ProfileLegacyLink()` собирает именно этот вид; комментарий: «official qWDTT client currently consumes the original wdtt:// URI».

Типичные порты по умолчанию (из конфигов и ссылок, не из «обычая»): DTLS `56000`, WG `56001`, admin/direct часто `56002`, RAW `56003`, локальный listen/VPN `9000`.

**B. Query-формат `qwdtt://config?…`**

Пример из `qWDTT-linux/url_parser.go` (`parseQwdttConfigURL`):

```
qwdtt://config?name=Дом&peer=1.2.3.4:56000&hashes=хеш1,хеш2&workers=18&port=9000&pass=секрет
```

Обязательны `peer` и `pass`. `workers` должен быть > 0 и кратен 9 (у qWDTT-linux; в LucX дефолт workers в конфиге sidecar — 16, это поле профиля, не обязательно кратно 9 на стороне панели). `code2fingers` принимает и более широкое семейство ключей (`password`/`pass`, `hashes`/`vk`/`vkHashes`/`hash`, `dtls_port`/`server_port`, `qwdtt:` без `//`).

**C. `wdtt://` + Base64(JSON)** — `ildarmaga/wdtt/pkg/sharelink/codec.go`. Colon-формат при декодировании в этой библиотеке отвергается как «устаревший». Это формат панели WDTT, его нужно уметь читать, но не считать единственным.

**D. JSON-профиль / ZIP приложения** — `code2fingers/client/link.go` (`profileJSON`): JSON или Base64(JSON) с полями `peer`, `password`/`pass`, `hashes`/`vkHashes`, `port`/`listenPort`, `name`.

Ссылка вида `https://vk.com/call/join/…` — это **не** адрес сервера, а носитель VK hash (нормализация в `link.go` / `normalizeVKHash`).

### 4.2. Подписки

- qWDTT-linux (`subscription.go`): HTTPS JSON `{subscriptionName, groupName, description, trafficUsedMb, trafficLimitMb, updatedAt, version, profiles|servers:[{name,peer,hashes|vkHashes,workers|workersPerHash,port|listenPort,password|pass}]}`. Хеши обязательны. Обновление подписки **заменяет** связанные профили.
- LucX (`internal/sub/qwdtt_app_sub.go`): User-Agent с префиксом `qWDTT-Subscription` (сравнение в нижнем регистре: `qwdtt-subscription`). Тело — JSON (иногда Base64) с теми же полями трафика; построчный список `qwdtt://config` приложение воспринимает как **одну** URI, поэтому панель отдаёт именно JSON. HWID приложение не присылает.

Для роутерного клиента Этапа 1 достаточно: разбор `wdtt://` (colon и base64-json), `qwdtt://config?…`, JSON-подписки LucX/qWDTT-linux, ручной `config.json`.

### 4.3. Авторизация и обмен ключами

Управляющий канал (из `SpaceNeuroX/qwdtt-openwrt/client/protocol.go`):

- `GETCONF:<localPort>|<deviceID>|<password>` → текст WireGuard-конфига, `NOCONF`, либо `DENIED:wrong_password|expired|device_mismatch|…`
- `GETCONF_RAW:<deviceID>|<password>` → `RAWCONF:<ip>|<dns>|<mtu>`
- `AUTH:<deviceID>|<password>` — привязка соединения к устройству (без разбора ответа в этой функции)

Это **не** отдельный PKI. Пароль — preshared secret. Привязка к `device_id` может дать `device_mismatch`.

Ключ обёртки датапафа (из `SemerDevLab/.../internal/qwdtt/crypto.go`, комментарий «matches the WDTT-WRAP-v1 derivation used by wdtt-server»):

```
HKDF-SHA256(secret=password, salt="WDTT-WRAP-v1", info="rtp-obfs/chacha20poly1305") → 32 байта
KeyID = hex(SHA256("WDTT-WRAP-ID-v1\x00"+password)[:8])
```

Пакеты маскируются под RTP (`wrap.go`: SSRC, sequence, timestamp с шагом как у аудио 48 kHz, AEAD ChaCha20-Poly1305, nonce из SSRC+seq+ts).

VK: клиенту нужны живые call-hash (до 4 в нормализаторах Keenetic/панелей). Получение credentials TURN и прохождение captcha реализованы в `creds.go` / `captcha_v2.go` клиентов OpenWrt и qWDTT-linux (анонимный `vkcalls`, режим `vk_auth`). Это отдельный, довольно тяжёлый HTTP/TLS-стек (`bogdanfinn/tls-client`).

Веб-панель SemerDevLab авторизуется учётными данными Keenetic (`X-NDM-Challenge` / `X-NDM-Realm`, MD5+SHA256) — это UI сервера, не протокол туннеля.

### 4.4. Транспорт

По коду и README, не по догадкам:

| Путь | Что это | Где подтверждено |
|---|---|---|
| DTLS UDP к VPS (обычно :56000) | Управляющий канал GETCONF / сессии | `protocol.go`, `dtls.go`, конфиги |
| VK TURN (STUN/TURN, pion) | Релей медиаподобного трафика | README qWDTT / OpenWrt / qWDTT-linux |
| RAW UDP :56003 | Сырые IP без WG, с wrap/obfs | SpaceNeuroX README: «Поддерживается только RAW-IP» |
| ListenDirect / `no_dtls` | Прямой RTP-obfs listener, порт часто 56002 | `link.go` (`linkDirectPort`), LucX `ListenDirect` |
| `turn_tcp` | Опция в `files/etc/qwdtt/config.json` (OpenWrt) | Поле есть; поведение — в клиентском коде TURN |
| QUIC | Только как **косвенная** зависимость `tls-client` / utls, не туннель | `go.mod` indirect `quic-go-utls`, `qpack` |
| TCP туннеля «как у VLESS» | Не найден как основной mode | — |

### 4.5. Как создаётся туннель

- **Нативный Linux TUN.** `qwdtt-openwrt/client/raw_tun_native_linux.go`: `unix.Open("/dev/net/tun")`, `IoctlIfreq(TUNSETIFF, IFF_TUN|IFF_NO_PI)`, затем `ip addr/link`, отдельная таблица маршрутов `51820`, `ip rule iif <lan> lookup 51820`, включение `ip_forward`. Системный вызов классический, есть в Linux 2.6+ / 4.9.
- **Маршрутизация LAN, а не хоста.** README SpaceNeuroX: трафик LAN идёт в туннель, сам роутер сохраняет прямой WAN, чтобы сессии VK TURN не зацикливались. Это критично и для Keenetic.
- **WireGuard.** На сервере и в части клиентов — userspace `golang.zx2c4.com/wireguard` и/или `wireguard-tools` + `kmod-wireguard` (OpenWrt WDTT, SemerDevLab server). qWDTT-linux ещё использует `wireproxy` и SOCKS5 через gVisor. SemerDevLab прямо пишет: без TUN прозрачный LAN-роутинг невозможен, «наличие только UDP-сокетов недостаточно».
- **SOCKS5** — локальный прокси в Linux CLI и в коде OpenWrt-клиента (`socks5.go`), но SpaceNeuroX в README этой сборки WG и SOCKS «намеренно не включены» (`-tags=openwrt`).
- **sing-box / xray / tun2socks в клиенте роутера не используются.** Xray появляется на **серверной** стороне WDTT/LucX (`RouteThroughXray`, `wdtt-xray`).

## 5. Разбор кодовых баз: что брать, что адаптировать, чего нет

### 5.1. SpaceNeuroX/qwdtt-openwrt — лучшая точка старта для RAW-клиента

Структура: `client/*.go` + `files/etc/{config,init.d,qwdtt,uci-defaults}` + `install.sh`.

Конфиг (`files/etc/qwdtt/config.json`): `peer` (для RAW обычно `:56003`), `hashes[]`, `password`, `device_id`, `workers` (9), `dns`, `obfs=audio`, `captcha_mode`, `vk_auth`, `vk_anon_path`, `no_dtls`, `turn_tcp`, `tun_name=qwdtt0`, `lan_interface=br-lan`.

CI (`.github/workflows/build.yml`): `x86_64` (amd64), `aarch64` (arm64), `armv7` (arm/GOARM=7), `mipsel` (mipsle, **GOMIPS=softfloat**), Go 1.26.x, `CGO_ENABLED=0`, тег `openwrt`.

Ограничения: нет WireGuard в этой сборке; рассчитан на OpenWrt 25.12+ / `firewall4` (в README); нет Entware/NDMS; LAN по умолчанию `br-lan`, на Keenetic обычно `br0`.

### 5.2. code2fingers/qwdtt-openwrt — самый полный роутерный клиент

Форк SpaceNeuroX. Добавлены режим WireGuard, пакеты `qwdtt-client` и `luci-proto-qwdtt`, feed, более широкий парсер ссылок, матрица архитектур OpenWrt 24.10 и 25.12 (включая `mipsel_24kc` / ramips-mt7621, `mips_24kc` BE, arm, aarch64, riscv64, i386; softfloat на MIPS; hardfloat не ставят на softfloat-цели — комментарий в `.github/scripts/openwrt-arches.sh`). Требует OpenWrt 24.10 или 25.12, 7–15 МБ места. **Не покрывает KeeneticOS/Entware.**

В дереве есть `keys/qwdtt.pem` и `keys/qwdtt-usign.pub` (ключи подписи feed). В наш репозиторий их копировать нельзя.

### 5.3. SemerDevLab/qWDTT_Server_Keenetic — образец упаковки Entware, но не клиент

Полезное:

- Цели сборки (`scripts/keenetic-targets.ps1`): `mipsle`+`GOMIPS=softfloat` → IPK `mipsel-3.4`; `arm`+`GOARM=7` → `armv7-3.2`; `arm64` → `aarch64-3.10`. Имена файлов релизов: `qwdtt_<вер>_mipsel-3.4-kn.ipk` и аналоги.
- Init `/opt/etc/init.d/S99qwdtt`, конфиг `/opt/etc/qwdtt/config.json`.
- Хук NDMS `scripts/60-qwdtt-netfilter.sh`: **iptables** (не nftables), MASQUERADE, TCPMSS clamp, цепочки `QWDTT_PROFILE_*`, интерфейс `wdtt0`. Для клиента эти правила нужно будет переосмыслить (исключения под TURN/VPS, политика LAN→TUN), но инструмент верный для Keenetic.
- Документ `QWDTT_PORTING.md`: режимы `client`/`server`, routing `all`/`selective`, требование TUN и WG (модуль ядра или userspace).

Не реализовано (проверено по коду):

- `internal/qwdtt/config.go` определяет только `ModeServer` (`type Mode`, константа единственная).
- `Service.Start()` **всегда** вызывает `startServer` и игнорирует `Config.Mode`.
- `startClient()` — заглушка с ошибкой `client transport backend is not configured`.
- Структуры `ClientConfig` (peer, порты, password, vkHashes, workers) есть, транспорта клиента нет.

Лицензионный риск: нет `LICENSE`, GitHub `license: null`. README ссылается на SpaceNeuroX (GPL-3.0), но юридически этот репозиторий не размечен. Для Этапа 1 опираться на **явно GPL-3.0** исходники; паттерны IPK/NDMS можно воспроизвести самостоятельно.

### 5.4. segmenko/qWDTT-linux — справочник, не база для 4.9

Режимы: WireGuard TUN, Raw TUN/TAP, SOCKS5/gVisor; профили, подписки, bypass, auto-switch, QR. Сборки CI — только **amd64 и arm64**. README, раздел «Требования»: **«Версия ядра => 4.14 (MSS clamp, стабильность для режима Raw)»**, плюс systemd, D-Bus, `cap_net_admin`. Код `internal/core/tun_linux.go` тянет `github.com/google/nftables` и `vishvananda/netlink`.

Для KN-1913 это блокирующие зависимости. Разбор URI/подписок и протокол — переиспользовать идеями/парсерами, датапаф и firewall — нет.

### 5.5. samur005/WDTT-OpenWRT и cWDTT/WDTT-OpenWRT

Это клиент **WDTT** (не qWDTT-бренда) для OpenWrt 24.10+/25.x: LuCI, selective routing через **nftables + nftset + dnsmasq-full**, `kmod-wireguard`, RAW через `kmod-tun`. В дереве `samur005` на исследованном коммите — один статический бинарник `bin/wdttd-linux-arm64` (ELF aarch64, statically linked, stripped, ≈12 МБ). Цель README — Cudy TR3000 256MB. Для Keenetic 4.9/iptables и для универсального qWDTT-клиента это скорее справочник UX и routing policy, не прямой порт.

### 5.6. LucX (`samur005/lucx-ui-samur005`)

Серверная панель, не клиент роутера. Важно:

- Sidecar `third_party/sidecars/linux-amd64/qwdtt-linux-amd64.gz` ≈ 3.8 МиБ gzip / ≈ 9.4 МиБ ELF amd64 static — сборка **сервера** SpaceNeuroX `v1.4.4` (`a296c57e`) плюс `third_party/patches/qwdtt-subnet.patch` (подсеть `10.68.66.1/16`). Других архитектур sidecar в дереве нет.
- Генерация ссылок: `internal/lucx/tunnel/qwdtt.go`, `internal/util/link/outbound.go` (`qwdtt://` и `wdtt://`).
- Подписки приложения: `internal/sub/qwdtt_app_sub.go` (см. §4.2).

Лицензия репозитория: GPL-3.0 плюс `LICENSE-PolyForm-Noncommercial.txt`. Заголовок `qwdtt.go` указывает **PolyForm Noncommercial 1.0.0** («Commercial use … requires explicit written permission»). Код панели LucX в клиент роутера копировать нельзя без учёта этой лицензии; форматы ссылок/подписок можно реализовать независимо по наблюдаемому протоколу и по GPL-клиентам.

### 5.7. ildarmaga/wdtt == samur005/wdtt

Сервер+панель на VPS (DTLS, userspace WG, NAT, опциональный Xray), GPL-3.0. Нужен как спецификация серверной стороны и API (`docs/SERVER.md`, `docs/API.md`), не как код роутера.

## 6. Матрица архитектур

| Цель | GOOS/GOARCH | Доп. флаги | Пакет / артефакт, уже существующий у upstream | Примечание для этого проекта |
|---|---|---|---|---|
| Keenetic mipsel (KN-1913, MT7621, Entware `mipsel-3.4_kn`) | `linux/mipsle` | `GOMIPS=softfloat`, `CGO_ENABLED=0` | SemerDevLab IPK `*_mipsel-3.4-kn.ipk` (сервер); SpaceNeuroX/code2fingers собирают `mipsel` клиент под OpenWrt | **Приоритет Этапа 1.** Статическая сборка на этой машине успешна (см. §9). `file(1)`/`readelf`: MIPS32, Soft float, statically linked, ≈15 МиБ |
| Keenetic ARMv7 | `linux/arm` | `GOARM=7`, `CGO_ENABLED=0` | SemerDevLab `armv7-3.2-kn` | Сборка клиента SpaceNeuroX здесь успешна, ≈14 МиБ |
| Keenetic AArch64 | `linux/arm64` | `CGO_ENABLED=0` | SemerDevLab `aarch64-3.10-kn` | Сборка успешна, ≈13 МиБ |
| OpenWrt ramips/mt7621 (`mipsel_24kc`) | `linux/mipsle` | softfloat | code2fingers feed; SpaceNeuroX `mipsel` | Ядро OpenWrt обычно новее 4.9 (24.10 ≈ 6.x) — проще, чем Keenetic |
| OpenWrt MIPS BE (`mips_24kc`, ath79 и т.п.) | `linux/mips` | softfloat | только code2fingers (SpaceNeuroX BE не собирает) | Включить в матрицу OpenWrt |
| OpenWrt ARMv7 / ARM64 / x86_64 | arm / arm64 / amd64 | GOARM=7 где нужно | оба OpenWrt-проекта | — |
| Прочее (riscv64, i386), big-endian ARM | см. `openwrt-arches.sh` | — | code2fingers частично | Не цель первой очереди |

Статический Go-бинарник **не использует** `/opt/lib/ld-2.27.so`. Это снимает главную проблему glibc 2.27 на Entware, если не включать CGO и не линковать системные `.so`.

## 7. Риски: Linux 4.9, Keenetic KN-1913, OpenWrt

### 7.1. Что должно работать на 4.9

- `/dev/net/tun` + `TUNSETIFF` + `IFF_NO_PI` (используется OpenWrt-клиентом).
- `ip addr/link/route/rule` (policy routing с таблицей 51820) — в 4.9 есть.
- `iptables` NAT/filter/mangle, `TCPMSS --clamp-mss-to-pmtu` (хук SemerDevLab). Не путать с формулировкой qWDTT-linux про «MSS clamp на ≥ 4.14» — это требование **их** реализации, не самого iptables.
- pion DTLS/TURN и ChaCha20-Poly1305 — userspace.
- `getrandom` (ядро ≥ 3.17), epoll — есть в 4.9.

### 7.2. Что опасно или неприменимо на KN-1913

| Риск | Суть | Митигация |
|---|---|---|
| Ядро 4.9 vs требование qWDTT-linux ≥ 4.14 | Документировано автором CLI | Не брать nftables/TUN-стек qWDTT-linux; базироваться на OpenWrt RAW-клиенте и проверять на живом KN-1913 |
| nftables / `google/nftables` | Keenetic опирается на iptables + NDMS `netfilter.d` | Только iptables (+ хуки NDMS) на Entware; nft/fw4 — только OpenWrt |
| `kmod-wireguard` | В штатном KeeneticOS 4.9 модуля может не быть | RAW-IP как режим по умолчанию; WG — через userspace либо если модуль реально есть |
| Выравнивание atomics на 32-bit MIPS/ARM | SpaceNeuroX `v1.0.2` как раз «Fix atomic alignment on 32-bit routers»; `atomic.Int64` в структурах должен быть 8-байтово выровнен | Сохранить/повторить этот фикс; тестировать именно mipsle/armv7 |
| Размер бинарника 13–15 МиБ | Тяжёлые зависимости (tls-client, pion, captcha) | Приемлемо для KN-1913 (обычно 256 МиБ RAM, Entware часто на накопителе); на OpenWrt с 16 МиБ flash — нет |
| captcha/VK HTTP-стек | Сложен, хрупок к изменениям VK, требует времени CPU на softfloat MIPS | Кэш credentials, ограничение воркеров (кратность 9), таймауты; без живого хеша туннель не поднимется |
| Зацикливание TURN через туннель | Если default route роутера уйдёт в TUN | Как в OpenWrt-клиенте: в туннель — только LAN (`iif br0` / `br-lan`), WAN роутера прямой |
| Go 1.26/1.27 runtime на ядре 4.9 | Сборка проходит, **запуск на 4.9 не проверен** | Обязательная проверка на устройстве или в qemu-mipsel с ядром 4.9 на Этапе 1–2 |
| `ISA: MIPS32` без явного r2 в `readelf` | Бинарник Go mipsle; MT7621 — MIPS32r2, код r1 обычно выполняется | Проверка на железе |
| Нет клиентского режима в SemerDevLab | Нельзя «просто поставить IPK и включить client» | Реализовать клиент в этом репозитории |
| Память и 9×N воркеров | Несколько хешей × 9 потоков на слабом MT7621 | Консервативный default `workers=9`, один hash |

### 7.3. OpenWrt

Готовые клиенты ориентированы на 24.10/25.12 (ядра 6.x, `procd`, apk или opkg, `firewall4`). Конфликт зон/таблиц 51820 с другими VPN (WireGuard, OpenClash) нужно учитывать — WDTT-OpenWRT как раз описывает совместную работу с OpenClash. Для старых OpenWrt 19.07/21.02 (ещё ближе к 4.14/5.4) готовой поддержки в исследованных README нет.

## 8. Лицензии и ограничения распространения

| Проект | Лицензия по фактам репозитория |
|---|---|
| amurcanov/proxy-turn-vk-android, SpaceNeuroX/proxy-turn-vk-android, qWDTT-linux, оба qwdtt-openwrt, ildarmaga/wdtt, samur005/wdtt, samur005/WDTT-OpenWRT | GNU GPL-3.0 (файл LICENSE) |
| samur005/lucx-ui-samur005 | GPL-3.0 **и** PolyForm Noncommercial (отдельные файлы компонента LucX, в т.ч. `internal/lucx/tunnel/qwdtt.go`) |
| SemerDevLab/qWDTT_Server_Keenetic | Файл лицензии отсутствует, API GitHub: `license: null` |
| PWDTT (luminescq / ildarmaga/pwdtt-client) | GPL-3.0 (указано в LICENSE wdtt) |

Следствия для `qwdtt-router-client`:

- Производная от GPL-клиентов должна быть **GPL-3.0**.
- Не копировать исходники LucX с заголовком PolyForm Noncommercial.
- Не коммитить чужие бинарники (`wdttd-linux-arm64`, sidecar `.gz`, ключи `keys/qwdtt.pem`).
- Не коммитить секреты, хеши звонков, подписки.

## 9. Тулчейн на машине разработки

Проверено 30.11.2026 (вечер, Europe/Amsterdam):

| Инструмент | Состояние |
|---|---|
| `gh` | авторизован как `samur005`, scope `repo, workflow, gist, read:org` |
| `git` | 2.47.3; identity `samur005 <samur_005@mail.ru>` |
| `go` | **go1.27.3 linux/amd64** |
| `gcc` | Debian 14.2.0 (только хост x86_64); `g++` нет |
| `rustc` / `cargo` | 1.85.1 — для этого проекта не нужен |
| `python3` | 3.13.5 |
| `node` | v24.22.1 |
| `mipsel-linux-gnu-gcc`, `arm-linux-gnueabihf-gcc`, `aarch64-linux-gnu-gcc` | **нет** |
| `docker`, `make`, `cmake`, `musl-gcc`, `clang` | **нет** |

Практическая проверка (исходники `SpaceNeuroX/qwdtt-openwrt/client` @ `1d350b5`, `go build -tags=openwrt -trimpath -ldflags='-s -w'`, `CGO_ENABLED=0`):

```
GOOS=linux GOARCH=mipsle GOMIPS=softfloat  →  ELF 32-bit LSB, MIPS32, soft float, static, ~15MiB
GOOS=linux GOARCH=arm    GOARM=7           →  ELF 32-bit LSB, ARM EABI5, static, ~14MiB
GOOS=linux GOARCH=arm64                    →  ELF 64-bit LSB, aarch64, static, ~13MiB
```

Все три команды завершились с кодом 0. Запуск на целевом ядре 4.9 **не** выполнялся (нет KN-1913 и нет qemu-стенда в этой проверке).

Для Этапа 1 достаточно установленного Go. Кросс-gcc и docker понадобятся только если появится CGO или сборка OpenWrt SDK на этой машине; пакеты OpenWrt разумнее собирать в GitHub Actions по образцу code2fingers.

## 10. Пробелы и недостающие данные

1. Поведение клиента SpaceNeuroX/code2fingers на **Linux 4.9** и на Entware (пути `/opt`, `br0`, отсутствие `procd`/`uci`, NDMS firewall) не проверено на железе.
2. Совместимость runtime Go 1.26/1.27 с ядром 4.9 не подтверждена запуском.
3. Наличие `/dev/net/tun` и (опционально) kernel WireGuard на конкретных прошивках Keenetic KN-1913 — только из документации SemerDevLab, не из снятого с устройства отчёта.
4. Живой qWDTT-сервер и актуальные VK hash для e2e в этом этапе не использовались (и не должны попадать в публичный репозиторий).
5. Полная бинарная совместимость colon-`wdtt://`, base64-`wdtt://`, `qwdtt://config` и JSON-подписок разных панелей (LucX v1.4.4 sidecar vs Android v1.4.5, WDTT panel, SemerDevLab) не прогнана общим тестовым корпусом ссылок.
6. Клиентский режим SemerDevLab так и остаётся заглушкой — рассчитывать на готовый Entware-клиент нельзя.
7. Юридический статус копирования кода SemerDevLab неясен из-за отсутствия LICENSE.
8. Не исследовался в исходниках (только упоминания) `amurcanov/csqtt` как «продолжение» архивного WDTT — это уже другой протокол/линейка; в матрицу qWDTT его не включаем, пока не потребуется отдельно.
9. Текст исходного ТЗ субагент не читал напрямую (файл вложения недоступен этому агенту); исследование выполнено по разделу 2 / Этапу 0, как они сформулированы в задании на этот этап.

## 11. Рекомендации для Этапа 1

Архитектурный план (без реализации в этом коммите):

1. Новый Go-модуль в этом репозитории, лицензия GPL-3.0, общий пакет протокола (URI, подписка, GETCONF/GETCONF_RAW, WRAP-v1, TURN/DTLS), перенесённый **с явной атрибуцией** из GPL-клиентов SpaceNeuroX / code2fingers, с фиксом выравнивания 32-bit.
2. Два тонких платформенных бэкенда:
   - **entware/keenetic**: init `S99`, конфиг `/opt/etc/qwdtt`, TUN + `ip rule` с `iif br0` (настраиваемо), iptables + `netfilter.d`, без nftables/D-Bus/systemd;
   - **openwrt**: procd/uci, `kmod-tun`, таблица 51820, совместимость с LuCI во второй итерации (можно опереться на структуру code2fingers, не копируя ключи feed).
3. Режим по умолчанию на KN-1913 — **RAW-IP** (меньше зависимость от kernel WG). WireGuard — отдельным режимом, если TUN+userspace или модуль доступны.
4. CI: матрица из §6, `CGO_ENABLED=0`, softfloat для MIPS, артефакты IPK/tar, без коммита бинарников в `main`.
5. На Этапе 1 — компиляция и unit-тесты парсеров/обёртки; на Этапе 2 — запуск на KN-1913 (нужен SSH/доступ пользователя) и сверка с живым сервером.

Блокирующие вопросы к владельцу репозитория вынесены в отчёт о сдаче Этапа 0 (не дублируются здесь, чтобы документ оставался чисто исследовательским).
