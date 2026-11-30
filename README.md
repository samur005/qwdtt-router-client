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

**Этап 1 завершён (архитектура и API).** Кода клиента в репозитории ещё нет — реализация начнётся на Этапе 2 (прототип на Linux и кросс-сборка под Keenetic).

- Исследование исходников: [`docs/RESEARCH.md`](docs/RESEARCH.md) (Этап 0).
- Архитектура модулей, хранение, сеть KN-1913, машина состояний: [`docs/ARCHITECTURE.md`](docs/ARCHITECTURE.md).
- Спецификация HTTP API: [`docs/API.md`](docs/API.md).

## Платформы сборок (закладываются сразу)

| Цель | Go | Пакет |
|---|---|---|
| Keenetic mipsel (KN-1913) | `linux/mipsle`, `GOMIPS=softfloat` | IPK `mipsel-3.4-kn` |
| Keenetic ARMv7 | `linux/arm`, `GOARM=7` | IPK `armv7-3.2-kn` |
| Keenetic AArch64 | `linux/arm64` | IPK `aarch64-3.10-kn` |
| OpenWrt 24.10 / 25.12 | mipsle / mips / arm / arm64 | позже, после запуска на KeeneticOS |

## Лицензия

Проект распространяется под **GNU GPL-3.0**, как GPL-клиенты [SpaceNeuroX/qwdtt-openwrt](https://github.com/SpaceNeuroX/qwdtt-openwrt) и [code2fingers/qwdtt-openwrt](https://github.com/code2fingers/qwdtt-openwrt). Текст `LICENSE` будет добавлен вместе с первым кодом на Этапе 2. Исходники под PolyForm Noncommercial и деревья без указанной лицензии не копируются.
