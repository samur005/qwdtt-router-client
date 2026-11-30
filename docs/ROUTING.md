# Маршрутизация qWDTT Router Client

Клиент **не меняет default route таблицы `main`**. Отобранный трафик помечается собственным fwmark (`0x5144` и пул) и уходит в свою таблицу (`25180` и пул) с default через `qwdtt0`. WAN и адреса самого qWDTT-сервера всегда идут напрямую (endpoint bypass).

## Глобальные режимы

- `direct-default` — всё напрямую, в туннель только правила с `action=vpn`.
- `vpn-default` — всё в туннель, кроме правил и пресетов `action=direct`.
- `exceptions-only` — в туннель только явные `vpn`-правила; остальное напрямую.

Селекторы правил: устройство, MAC, IPv4, CIDR, домен, список доменов, протокол/порт. Приоритет — числом по возрастанию (меньше = раньше). IPv6 в RAW на KN-1913 не применяется.

Правила с доменами наполняют ipset `QWDTT_DOM_VPN` / `QWDTT_DOM_DIRECT` через dns-manager (A и цепочки CNAME, учёт TTL). Если устройство использует **DoH/DoT** или DNS мимо роутера, доменные правила для него **не работают**.

## Пресеты DIRECT (белые списки)

Пресеты включаются одним переключателем в Web UI (раздел «Маршрутизация») или через `/api/v1/routing/presets`. Они создают обычные правила `routing-engine` с идентификаторами `preset:<id>:…` и не трогают чужие правила.

| ID | Назначение |
|---|---|
| `local-private-direct` | RFC1918 и link-local (10/8, 172.16/12, 192.168/16, 169.254/16) — чтобы LAN не уходил в VPN при режиме «VPN по умолчанию». |
| `ru-gov-direct` | Госуслуги и госсервисы РФ (`gosuslugi.ru`, `nalog.gov.ru`, `mos.ru`, `cbr.ru`, `pochta.ru`, `rzd.ru`, `sfr.gov.ru` и др.). |
| `ru-banks-direct` | Банки и платежи (`sberbank.ru`, `tbank.ru` / `tinkoff.ru`, `vtb.ru`, `alfabank.ru`, `sbp.nspk.ru`, `yoomoney.ru`, `finance.ozon.ru` и др.). |
| `ru-services-direct` | Популярные сервисы (Яндекс, VK, MAX, Mail.ru, Ozon, Wildberries, Avito, Кинопоиск, 2GIS, Rutube, Дзен). |
| **`ru-whitelist-direct`** | **Единый белый список** ключевых сервисов из списков выше — один общий переключатель. |

Свой список: текст (домен или CIDR на строку) или URL. Действие `DIRECT` или `VPN`. API: `POST /api/v1/routing/presets/import`.

## Kill Switch и bypass

Kill Switch (выключен по умолчанию) не должен срабатывать до появления TUN и набора endpoint. Endpoint (IP сервера / TURN) всегда в обход туннеля, иначе соединение рекурсивно обрывается. При остановке снимаются **только** цепочки `QWDTT_*`, свои ip rule и свои ipset.
