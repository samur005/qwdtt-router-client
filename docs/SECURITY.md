# Безопасность

- Пароль панели, пароли профилей, hashes и токены хранятся в JSON с правами `0600`, запись атомарная (tmp + fsync + rename).
- API и Web UI по умолчанию на `127.0.0.1:8787`. На роутере явно задайте bind на адрес LAN (`br0`/`br1`), **не** на WAN `eth3` и не на `0.0.0.0`, если нет отдельной фильтрации.
- Сессия: cookie `qwdtt_session` (HttpOnly, SameSite=Lax) и CSRF-заголовок `X-CSRF-Token` для изменяющих запросов. Bearer-токен CSRF не требует.
- Во всех JSON-ответах API и в журналах маскируются `password`, `pass`, `hashes`, `token`, `secret` и соседние поля. `csrfToken` выдаётся только на login/setup/`/auth/csrf`.
- Клиент не копирует код под PolyForm Noncommercial и деревья без лицензии. Лицензия проекта — GPL-3.0-or-later, см. `LICENSE` и `NOTICE`.
- Сетевые запреты: fwmark `0x3001`, `0xffffa00`, `0xffffaaa`; таблицы `301`, `4096`, `16386`, `16394`; интерфейс `t2s1`; цепочки `_NDM_*`, `HRNEO_CONNMARK`. Глобальный `iptables -F` и смена default route в `main` запрещены в коде.
- Rollback и `prerm` снимают только `QWDTT_*`.
- Импорт подписок и списков доменов ходит по указанному URL; не вставляйте в URL секреты — если токен всё же оказался в query, в API он маскируется.
