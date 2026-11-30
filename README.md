# qWDTT Router Client

Универсальный **клиент qWDTT** для роутеров:

- **KeeneticOS + Entware** (цель первой очереди: Keenetic Giga KN-1913, MT7621, MIPS32, ядро Linux 4.9, `mipsel-3.4_kn`, glibc 2.27);
- **OpenWrt** (musl; MIPS LE/BE, ARMv7, ARM64, x86_64).

Клиент подключает роутер к личному qWDTT/WDTT-серверу через VK TURN (DTLS/RTP-обфускация) и направляет трафик устройств LAN в туннель (`qwdtt0` / `wdtt0`).

## Цели

- Один кодовый базовый клиент с платформенными бэкендами (Entware/iptables+NDMS и OpenWrt/procd+firewall).
- Поддержка ссылок `wdtt://`, `qwdtt://config?…` и JSON-подписок, совместимых с панелями LucX / WDTT / qWDTT.
- Режимы туннеля: **RAW-IP** (нативный TUN) и, где это уместно, **WireGuard** (ядро или userspace).
- Статические бинарники `CGO_ENABLED=0` — без зависимости от `/opt/lib/ld-2.27.so` и без musl/glibc на этапе линковки.
- Пакеты: Entware IPK (`mipsel-3.4-kn`, `armv7-3.2-kn`, `aarch64-3.10-kn`) и пакеты/feed OpenWrt.

## Текущий статус

**Этап 0 завершён (исследование).** Исходный код клиента и сервера, форматы URI/подписок, транспорт, лицензии и риски для Linux 4.9 разобраны по фактам из публичных репозиториев. Отчёт: [`docs/RESEARCH.md`](docs/RESEARCH.md).

Кода клиента в этом репозитории пока нет — реализация начнётся на Этапе 1.

## Что уже известно (кратко)

Самый близкий готовый **клиент для роутера** — [SpaceNeuroX/qwdtt-openwrt](https://github.com/SpaceNeuroX/qwdtt-openwrt) (RAW-IP, GPL-3.0) и его развитие [code2fingers/qwdtt-openwrt](https://github.com/code2fingers/qwdtt-openwrt) (RAW + WireGuard, LuCI). Десктопный CLI [segmenko/qWDTT-linux](https://github.com/segmenko/qWDTT-linux) требует ядро **≥ 4.14** и nftables — его нельзя переносить на Keenetic 4.9 как есть.

Репозиторий [SemerDevLab/qWDTT_Server_Keenetic](https://github.com/SemerDevLab/qWDTT_Server_Keenetic) уже собирает Entware-IPK под `mipsel-3.4` / `armv7-3.2` / `aarch64-3.10`, но это в первую очередь **сервер**. Функция `startClient` возвращает ошибку `client transport backend is not configured`; `Start()` всегда запускает сервер.

Подробности, ссылки на файлы и коммиты, матрица архитектур и список пробелов — в отчёте Этапа 0.

## Лицензия

Проект будет распространяться под **GNU GPL-3.0** — как все основные исследуемые исходники qWDTT/WDTT. Точный текст лицензии появится вместе с первым кодом на Этапе 1.
