# qWDTT Router Client

Универсальный **клиент qWDTT** для роутеров. Сначала реализуется и запускается на **KeeneticOS + Entware**; OpenWrt — второй адаптер за тем же API, после запуска на Keenetic.

- **KeeneticOS + Entware** (главный приоритет: Keenetic Giga KN-1913, MT7621, MIPS32r2, ядро Linux 4.9, `mipsel-3.4_kn`; также сборки ARMv7 и ARM64).
- **OpenWrt 24.10 / 25.12** (отложено: `procd`, `fw4`/nftables, LuCI через `/api/v1`).

Клиент подключает роутер к личному qWDTT/WDTT-серверу через VK TURN (DTLS / RTP-обфускация `WDTT-WRAP-v1`) и направляет выбранный трафик LAN в туннель `qwdtt0`. Default route таблицы `main` не меняется.

Локальный Web UI: `http://<router-lan-ip>:8787`. Это **отдельная панель клиента**, она не выдаёт себя за интерфейс KeeneticOS.

## Текущий статус

**Этап 3 завершён (DNS, устройства, статистика, Web UI, пресеты маршрутизации, Entware IPK).**

Сделано для KeeneticOS / Entware (KN-1913, ARMv7, ARM64):

- DNS-менеджер и domain→ipset, защита от утечек только своими цепочками `QWDTT_*`.
- Обнаружение устройств LAN, переключатель VPN/DIRECT.
- Реальная проверка серверов и счётчики TUN (без фейковых цифр).
- Встроенный адаптивный Web UI (без внешних CDN, `go:embed`).
- Пресеты DIRECT: локальные сети, госуслуги РФ, банки и платежи, популярные сервисы, единый белый список `ru-whitelist-direct`, импорт своего списка.
- Init `S99qwdtt-router`, хук `netfilter.d`, пакеты `.ipk`.

Живой прогон на KN-1913 и личном qWDTT-сервере — следующий шаг (см. `docs/INSTALL_KEENETIC.md`). OpenWrt — после стабильного запуска на Keenetic.

## Установка на Keenetic (Entware)

На роутере, после Entware:

```sh
curl -fsSL https://raw.githubusercontent.com/samur005/qwdtt-router-client/main/scripts/install-keenetic.sh | sh
```

Интерактивное меню (установка, статус, смена адреса панели, сброс пароля, удаление и полное удаление):

```sh
curl -fsSL https://raw.githubusercontent.com/samur005/qwdtt-router-client/main/scripts/qwdtt-menu.sh | sh
```

После установки меню доступно в SSH как `qwdtt-menu` (`/opt/bin/qwdtt-menu`). Подробности — в [docs/INSTALL_KEENETIC.md](docs/INSTALL_KEENETIC.md).

## Документация

- [Установка на Keenetic](docs/INSTALL_KEENETIC.md)
- [Сборка](docs/BUILD.md)
- [Маршрутизация и пресеты](docs/ROUTING.md)
- [DNS и ipset](docs/DNS.md)
- [Безопасность](docs/SECURITY.md)
- [Диагностика](docs/TROUBLESHOOTING.md)
- [Архитектура](docs/ARCHITECTURE.md) · [API](docs/API.md) · [Исследование](docs/RESEARCH.md)
- [Журнал изменений](CHANGELOG.md)

## Локальный запуск (Linux)

```bash
export QWDTT_DATA_DIR="$PWD/tmp-data"
export QWDTT_BIND=127.0.0.1:8787
go run ./cmd/qwdtt-router serve -data-dir "$QWDTT_DATA_DIR" -bind "$QWDTT_BIND"
# http://127.0.0.1:8787 — задайте пароль панели
```

Подкоманды: `serve`, `netfilter-restore`, `rollback`, `version`.

## Сборка Entware .ipk

```bash
scripts/build-ipk.sh
# артефакты в /tmp/qwdtt-ipk (не коммитить в git):
#   qwdtt-router_*_mipsel-3.4_kn.ipk
#   qwdtt-router_*_armv7-3.2.ipk
#   qwdtt-router_*_aarch64-3.10.ipk
sha256sum /tmp/qwdtt-ipk/*.ipk
```

Тесты:

```bash
go test -v -count=1 ./...
go vet ./...
```

## Лицензия

GNU **GPL-3.0-or-later**. См. [`LICENSE`](LICENSE) и [`NOTICE`](NOTICE). Код под PolyForm Noncommercial и деревья без лицензии не копируются.
