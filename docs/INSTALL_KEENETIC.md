# Установка на KeeneticOS + Entware (KN-1913, ARMv7, ARM64)

Пакет ставится **только в `/opt`**. Default route таблицы `main` не меняется. Web UI — отдельная панель `http://<lan-ip>:8787`, это не интерфейс KeeneticOS.

## 0. Однострочная установка (рекомендуется)

На роутере (SSH после установки Entware), одной командой:

```sh
curl -fsSL https://raw.githubusercontent.com/samur005/qwdtt-router-client/main/scripts/install-keenetic.sh | sh
```

Интерактивное меню управления (из SSH; ввод идёт с `/dev/tty`, поэтому работает и через `curl | sh`):

```sh
curl -fsSL https://raw.githubusercontent.com/samur005/qwdtt-router-client/main/scripts/qwdtt-menu.sh | sh
```

После установки то же меню запускается локально:

```sh
qwdtt-menu
```

Пункты: 1 установка/обновление, 2 статус и URL Web UI, 3 старт/рестарт, 4 стоп с откатом `QWDTT_*`, 5 логи, 6 смена `QWDTT_BIND`, 7 сброс пароля панели, 8 rollback только своих правил, 9 удалить пакет (конфиги сохранить), 10 полностью удалить всё (подтверждение `y/N`), 0 выход. Без меню: `qwdtt-menu install|status|stop|reset-password|uninstall|purge`.

Скрипт установки (`scripts/install-keenetic.sh`) — POSIX `/bin/sh`, рассчитан на BusyBox `ash`. Он:

- проверяет `/opt/bin/opkg` и свободное место на `/opt` (ничего не пишет в `/`, временные файлы только в `/opt/tmp`);
- определяет архитектуру по `opkg print-architecture` (`mipsel-3.4_kn`, `armv7-3.2`, `aarch64-3.10`);
- берёт последний GitHub Release (или `QWDTT_VERSION`), скачивает `.ipk` и `SHA256SUMS`, проверяет сумму через BusyBox `sha256sum -c`;
- ставит или обновляет пакет через `opkg install`;
- обновляет `/opt/etc/init.d/S99qwdtt-router` (подхват `service.env` и команда `reset-password`);
- ставит интерактивное меню в `/opt/bin/qwdtt-menu`;
- сам определяет IPv4 `br0`, записывает `QWDTT_BIND` в `/opt/etc/qwdtt-router/service.env` (если файла ещё нет), запускает сервис и печатает URL панели.

Необязательные переменные: `QWDTT_VERSION=0.3.2`, `QWDTT_BIND=192.168.10.1:8787`, `QWDTT_ARCH=mipsel-3.4_kn`.

Если `curl` нет, скачайте скрипт через `wget` и запустите его как файл (так надёжнее, чем `wget -O- | sh`, если `wget` читает stdin):

```sh
wget -O /opt/tmp/install-keenetic.sh https://raw.githubusercontent.com/samur005/qwdtt-router-client/main/scripts/install-keenetic.sh
sh /opt/tmp/install-keenetic.sh
```

Дальше в этом документе — ручной путь (бэкап, выбор `.ipk`, `opkg install`), если однострочник не используете.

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

Проверка контрольной суммы (BusyBox `sha256sum` не понимает `--ignore-missing`, поэтому проверяйте одну строку своего файла либо кладите рядом только нужный `.ipk`):

```sh
grep "  qwdtt-router_0.3.2-1_mipsel-3.4_kn.ipk$" SHA256SUMS | sha256sum -c -
```

## 3. Установка

```sh
opkg install ./qwdtt-router_0.3.2-1_mipsel-3.4_kn.ipk
# preinst откажется ставить пакет, если на /opt меньше 32 МиБ или цель не /opt
# обновление поверх уже установленной версии:
# opkg install --force-reinstall ./qwdtt-router_0.3.2-1_mipsel-3.4_kn.ipk
```

Адрес панели задаётся в `/opt/etc/qwdtt-router/service.env` и переживает перезагрузку роутера (init-скрипт подхватывает этот файл при старте). По умолчанию без файла процесс слушает `127.0.0.1:8787`. Чтобы открыть панель с LAN, укажите адрес `br0` (на эталоне KN-1913 это `192.168.10.1`):

```sh
mkdir -p /opt/etc/qwdtt-router
cat > /opt/etc/qwdtt-router/service.env << 'EOF'
QWDTT_BIND=192.168.10.1:8787
EOF
chmod 600 /opt/etc/qwdtt-router/service.env
/opt/etc/init.d/S99qwdtt-router restart
/opt/etc/init.d/S99qwdtt-router status
```

Разовый запуск без правки файла: `QWDTT_BIND=192.168.10.1:8787 /opt/etc/init.d/S99qwdtt-router restart`. Не слушайте WAN (`eth3`). Откройте `http://192.168.10.1:8787` и задайте пароль панели.

Используйте **`v0.3.2`** (или однострочный установщик / `qwdtt-menu`, они берут последний релиз). Кратко по старым пакетам: `v0.3.0` Entware `opkg` отклонял (`Malformed package file`) — внешний `.ipk` был Debian `ar`, а не gzip-tar; `v0.3.1` проходил проверку архива, но `opkg` падал с `Segmentation fault` из-за пустого поля `Depends: ` в `control`.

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

## 5. Сброс пароля Web UI

Команда удаляет только сохранённый хэш пароля (`/opt/etc/qwdtt-router/auth.json`) и его резервные копии, затем перезапускает сервис. Сессии живут в памяти процесса и сбрасываются вместе с ним. Профили, подписки и правила маршрутизации не трогаются. После этого снова открывается экран первичной настройки пароля.

```sh
/opt/etc/init.d/S99qwdtt-router reset-password
```

Если init-скрипт ещё без этой подкоманды (пакет `v0.3.0` «как есть», без однострочного установщика):

```sh
/opt/etc/init.d/S99qwdtt-router stop
rm -f /opt/etc/qwdtt-router/auth.json \
      /opt/etc/qwdtt-router/auth.json.tmp.* \
      /opt/etc/qwdtt-router/backups/auth.json.*
/opt/etc/init.d/S99qwdtt-router start
```

Полное удаление всего, включая профили (с подтверждением `y/N`), удобнее через меню, пункт **10**, либо:

```sh
qwdtt-menu purge
```

## 6. Полное удаление и rollback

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
