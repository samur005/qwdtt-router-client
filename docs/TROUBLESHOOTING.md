# Диагностика

## Панель не открывается с LAN

По умолчанию процесс слушает `127.0.0.1:8787`. Задайте `QWDTT_BIND=<адрес-br0>:8787` и перезапустите `S99qwdtt-router`. Не слушайте `eth3`.

## Состояние не переходит в CONNECTED

Фейкового туннеля нет. Нужны живой qWDTT-сервер, рабочий VK hash, `/dev/net/tun` и ответ `GETCONF_RAW` / `GETCONF`. Смотрите `/opt/var/log/qwdtt-router.log` и `/api/v1/logs`. `DENIED:wrong_password|expired|device_mismatch` — ошибка протокола, не сети роутера.

## Пропал интернет после включения «VPN по умолчанию»

Включите пресет `local-private-direct`. Проверьте, что endpoint сервера в обходе (`ip rule` pref 25090, цепочка `QWDTT_BYPASS`). Не должно быть `default dev qwdtt0` в таблице `main`.

```sh
ip route show table main
ip route show table 25180
ip rule show
```

## Доменные белые списки не срабатывают

Скорее всего устройство использует DoH/DoT или DNS 8.8.8.8 мимо роутера. Это ограничение описано в `docs/DNS.md`. Проверка резолва: `GET /api/v1/dns/resolved?domain=gosuslugi.ru`. Если `ipset` нет на прошивке, смотрите `ipsetFallback` в `/api/v1/dns`.

## После обновления Keenetic пропали правила

Должен сработать `/opt/etc/ndm/netfilter.d/100-qwdtt-router.sh`. Вручную:

```sh
/opt/sbin/qwdtt-router netfilter-restore -data-dir /opt/etc/qwdtt-router
```

## Как снять всё своё, не трогая систему

```sh
/opt/sbin/qwdtt-router rollback -data-dir /opt/etc/qwdtt-router
iptables-save | grep QWDTT_ || echo ok
```

## Процесс не стартует, мало места

`preinst` требует ≥ 32 МиБ на `/opt`. `df -h /opt`. Не ставьте пакет на маленький системный `/`.
