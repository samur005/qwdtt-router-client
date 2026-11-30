# Установка на KeeneticOS + Entware (KN-1913, ARMv7, ARM64)

Пакет ставится **только в `/opt`**. Default route таблицы `main` не меняется. Web UI — отдельная панель `http://<lan-ip>:8787`, это не интерфейс KeeneticOS.

## 1. Бэкап перед установкой

На роутере (SSH / telnet, после установки Entware):

```sh
# свободное место и что /opt не системный корень маленького раздела
df -h /opt /
mount | grep /opt

# снимок текущих правил, которые клиент не должен портить
ip rule show > /opt/tmp/ip-rule.before
ip route show table main > /opt/tmp/ip-route-main.before
iptables-save > /opt/tmp/iptables.before
```

Сохраните профили, если обновляете уже установленный пакет: каталог `/opt/etc/qwdtt-router/` при апгрейде не удаляется.

## 2. Выбор пакета

| Устройство | Архитектура Entware | Файл |
|---|---|---|
| Keenetic Giga KN-1913 (MT7621, mipsel) | `mipsel-3.4_kn` | `qwdtt-router_*_mipsel-3.4_kn.ipk` |
| Keenetic ARMv7 | `armv7-3.2` | `qwdtt-router_*_armv7-3.2.ipk` |
| Keenetic ARM64 | `aarch64-3.10` | `qwdtt-router_*_aarch64-3.10.ipk` |

Проверка контрольной суммы:

```sh
sha256sum -c SHA256SUMS
```

## 3. Установка

```sh
opkg install ./qwdtt-router_0.3.0-1_mipsel-3.4_kn.ipk
# preinst откажется ставить пакет, если на /opt меньше 32 МиБ или цель не /opt
```

Запуск:

```sh
/opt/etc/init.d/S99qwdtt-router start
/opt/etc/init.d/S99qwdtt-router status
```

По умолчанию API/UI слушает `127.0.0.1:8787`. Чтобы открыть панель с LAN, укажите адрес `br0` (на эталоне KN-1913 это `192.168.10.1`):

```sh
QWDTT_BIND=192.168.10.1:8787 /opt/etc/init.d/S99qwdtt-router restart
```

Либо задайте bind в окружении/настройках и не слушайте WAN (`eth3`). Откройте `http://192.168.10.1:8787`, задайте пароль панели.

## 4. Проверка после запуска

```sh
# процесс и лог (ротация ~2×1 МиБ)
cat /opt/var/run/qwdtt-router.pid
tail -n 50 /opt/var/log/qwdtt-router.log

# свои правила есть, чужие на месте
ip rule show
iptables-save | grep QWDTT_
iptables-save | grep -E '_NDM_|HRNEO_CONNMARK|t2s1' | head
ip route show table main    # default не должен указывать на qwdtt0
ip route show table 25180   # default через qwdtt0 — только здесь

# tun
ls -l /dev/net/tun
ip -d link show qwdtt0
```

Хук `/opt/etc/ndm/netfilter.d/100-qwdtt-router.sh` после пересборки netfilter Keenetic вызывает `qwdtt-router netfilter-restore` и заново ставит **только** `QWDTT_*`.

## 5. Полное удаление и rollback

```sh
/opt/etc/init.d/S99qwdtt-router stop
/opt/sbin/qwdtt-router rollback -data-dir /opt/etc/qwdtt-router
opkg remove qwdtt-router

# профили по умолчанию сохраняются:
# rm -rf /opt/etc/qwdtt-router   # только если хотите стереть секреты и настройки

# проверка, что своих цепочек не осталось
iptables-save | grep QWDTT_ || echo "QWDTT gone"
ip rule show
ip route show table main
```

`prerm` пакета сам вызывает rollback только своих правил.
