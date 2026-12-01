# Changelog

## 0.3.2

- Entware `opkg` на Keenetic больше не падает с `Segmentation fault`: из `control` убрана пустая строка `Depends: ` (баг `parseDepends()`/`djb2_hash()` в opkg, см. smartdns/entware). Добавлены `Installed-Size` и `License`, пустые поля в `control` отвергаются при сборке.

## 0.3.1

- Формат Entware `.ipk` исправлен: внешний архив — gzip-tar (`./debian-binary`, `./data.tar.gz`, `./control.tar.gz`), не Debian `ar`. Пакет `v0.3.0` Entware `opkg` отклонял (`Malformed package file`).
- Интерактивное меню `scripts/qwdtt-menu.sh`, ставится в `/opt/bin/qwdtt-menu` (установка, статус, bind, сброс пароля, удаление и полное удаление).
- Init `S99qwdtt-router` читает `/opt/etc/qwdtt-router/service.env`, команда `reset-password` входит в пакет.
- Однострочная установка: `scripts/install-keenetic.sh` (`curl … | sh`).

## 0.3.0 — Этап 3 (KeeneticOS / Entware)

- DNS-менеджер, защита от утечек через `QWDTT_DNS`, domain→ipset (`QWDTT_DOM_VPN` / `QWDTT_DOM_DIRECT`) с TTL и fallback без ipset.
- Обнаружение устройств LAN (`/proc/net/arp`, `ip neigh`, DHCP leases), ручное добавление, переключатель VPN/DIRECT.
- `/api/v1/servers` с реальной проверкой доступности (без выдуманной задержки), статистика с `/sys/class/net/<tun>/statistics`.
- Встроенный адаптивный Web UI (HTML/CSS/JS, без CDN, `go:embed`), честно как отдельная локальная панель, не интерфейс KeeneticOS.
- Пресеты маршрутизации DIRECT: локальные сети, госуслуги РФ, банки и платежи, популярные сервисы, единый белый список `ru-whitelist-direct`, импорт своего списка (текст или URL).
- Init `S99qwdtt-router`, хук `netfilter.d/100-qwdtt-router.sh`, подкоманды `netfilter-restore` и `rollback`.
- Сборка Entware `.ipk` для `mipsel-3.4_kn`, `armv7-3.2`, `aarch64-3.10`.

## 0.2.0 — Этап 2

Ядро датапафа qWDTT, хранилище, машина состояний, Keenetic-бэкенд слотов/firewall, `/api/v1`, тесты и кросс-сборка.

## 0.1.0 — Этапы 0–1

Исследование, архитектура и спецификация API.
