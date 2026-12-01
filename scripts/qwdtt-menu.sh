#!/bin/sh
# qwdtt-menu.sh — интерактивное меню управления qwdtt-router на Keenetic Entware.
#
# На роутере:
#   curl -fsSL https://raw.githubusercontent.com/samur005/qwdtt-router-client/main/scripts/qwdtt-menu.sh | sh
# После установки (install-keenetic.sh или этот скрипт):
#   qwdtt-menu
#
# Неинтерактивно: qwdtt-menu {install|status|start|stop|logs|bind|reset-password|rollback|uninstall|purge|help}
# Ввод в интерактивном режиме всегда читается с /dev/tty (совместимо с curl | sh).
#
# Тело обёрнуто в функцию, чтобы `curl | sh` сначала целиком разобрал скрипт.

set -eu

qwdtt_menu_main() {
	REPO=${QWDTT_REPO:-samur005/qwdtt-router-client}
	RAW_BASE=https://raw.githubusercontent.com/${REPO}/main
	PATH=/opt/bin:/opt/sbin:/bin:/usr/bin:/sbin:/usr/sbin
	export PATH

	INIT=/opt/etc/init.d/S99qwdtt-router
	BIN=/opt/sbin/qwdtt-router
	DATA=/opt/etc/qwdtt-router
	ENVFILE=$DATA/service.env
	LOG=/opt/var/log/qwdtt-router.log
	MENU_DEST=/opt/bin/qwdtt-menu
	HOOK=/opt/etc/ndm/netfilter.d/100-qwdtt-router.sh
	PIDFILE=/opt/var/run/qwdtt-router.pid
	WORKDIR=""

	log() { printf 'qwdtt-menu: %s\n' "$*"; }
	die() { printf 'qwdtt-menu: %s\n' "$*" >&2; exit 1; }

	cleanup() {
		if [ -n "$WORKDIR" ] && [ -d "$WORKDIR" ]; then
			rm -rf "$WORKDIR"
		fi
	}
	trap cleanup EXIT INT TERM

	have() { command -v "$1" >/dev/null 2>&1; }

	ensure_workdir() {
		if [ -z "$WORKDIR" ]; then
			[ -d /opt ] || die "/opt не найден; нужен Entware"
			mkdir -p /opt/tmp
			WORKDIR=/opt/tmp/qwdtt-menu.$$
			rm -rf "$WORKDIR"
			mkdir -p "$WORKDIR"
		fi
	}

	try_download() {
		_url=$1
		_dest=$2
		if have curl; then
			curl -fsSL -o "$_dest" "$_url" </dev/null || return 1
		elif have wget; then
			wget -q -O "$_dest" "$_url" </dev/null || return 1
		else
			return 1
		fi
		[ -s "$_dest" ] || return 1
		return 0
	}

	have_tty() { [ -r /dev/tty ]; }

	# Prompt on the real terminal even when stdin is the script (curl | sh).
	read_tty() {
		if ! have_tty; then
			die "нет доступа к /dev/tty. Запустите скрипт из SSH-сессии либо вызовите с аргументом: qwdtt-menu install|status|start|stop|logs|bind|reset-password|rollback|uninstall|purge"
		fi
		if [ -n "${1:-}" ]; then
			printf '%s' "$1" > /dev/tty
		fi
		ans=""
		read -r ans </dev/tty || ans=""
	}

	pause_tty() {
		if have_tty; then
			printf 'Нажмите Enter для возврата в меню...' > /dev/tty
			read -r _pause </dev/tty || true
			printf '\n' > /dev/tty
		fi
	}

	installed() { [ -x "$BIN" ]; }

	pkg_version() {
		_v=""
		if [ -x "$BIN" ]; then
			_v=$("$BIN" version 2>/dev/null || true)
		fi
		if [ -z "$_v" ] && [ -x /opt/bin/opkg ]; then
			_v=$(/opt/bin/opkg list-installed qwdtt-router 2>/dev/null | awk '{print $3}' | head -n 1)
		fi
		if [ -n "$_v" ]; then
			printf '%s' "$_v"
		else
			printf '%s' "неизвестно"
		fi
	}

	service_state() {
		if [ -f "$PIDFILE" ]; then
			_pid=$(cat "$PIDFILE" 2>/dev/null || true)
			if [ -n "$_pid" ] && kill -0 "$_pid" 2>/dev/null; then
				printf 'запущен, pid %s' "$_pid"
				return 0
			fi
		fi
		printf '%s' "остановлен"
		return 1
	}

	current_bind() {
		_b=${QWDTT_BIND:-}
		if [ -z "$_b" ] && [ -f "$ENVFILE" ]; then
			_b=$(sed -n 's/^[[:space:]]*QWDTT_BIND=//p' "$ENVFILE" | tail -n 1 | tr -d '"' | tr -d "'")
		fi
		if [ -z "$_b" ]; then
			_b=127.0.0.1:8787
		fi
		printf '%s' "$_b"
	}

	ui_url() {
		_b=$(current_bind)
		case "$_b" in
			*:*) _h=${_b%:*} ;;
			*) _h=$_b ;;
		esac
		[ -n "$_h" ] || _h=127.0.0.1
		printf 'http://%s:8787' "$_h"
	}

	qwdtt_rules_summary() {
		_n=0
		if have iptables-save; then
			_n=$(iptables-save 2>/dev/null | grep -c 'QWDTT_' || true)
		elif have iptables; then
			_n=$(iptables-save 2>/dev/null | grep -c 'QWDTT_' || true)
		fi
		if [ -z "$_n" ]; then
			_n=0
		fi
		if [ "$_n" -gt 0 ] 2>/dev/null; then
			printf 'есть (%s строк iptables с QWDTT_)' "$_n"
		else
			printf '%s' "нет (цепочки QWDTT_* не найдены)"
		fi
	}

	detect_arch() {
		if [ -n "${QWDTT_ARCH:-}" ]; then
			printf '%s' "$QWDTT_ARCH"
			return 0
		fi
		[ -x /opt/bin/opkg ] || { printf '%s' "неизвестно"; return 0; }
		_out=$(/opt/bin/opkg print-architecture 2>/dev/null || true)
		got_mipsel=0
		got_armv7=0
		got_arm64=0
		ensure_workdir
		printf '%s\n' "$_out" > "$WORKDIR/opkg-arch.txt"
		while read -r f1 f2 f3 _ || [ -n "${f1:-}" ]; do
			[ -n "${f1:-}" ] || continue
			for name in "$f1" "$f2" "$f3"; do
				[ -n "$name" ] || continue
				case "$name" in
					mipsel-3.4_kn|mipsel-3.4) got_mipsel=1 ;;
					armv7-3.2|armv7-3.2_kn) got_armv7=1 ;;
					aarch64-3.10|aarch64-3.10_kn) got_arm64=1 ;;
				esac
			done
		done < "$WORKDIR/opkg-arch.txt"
		if [ "$got_mipsel" -eq 1 ]; then
			printf '%s' "mipsel-3.4_kn"
		elif [ "$got_armv7" -eq 1 ]; then
			printf '%s' "armv7-3.2"
		elif [ "$got_arm64" -eq 1 ]; then
			printf '%s' "aarch64-3.10"
		else
			printf '%s' "неизвестно"
		fi
	}

	print_header() {
		if installed; then
			_inst="установлен ($(pkg_version))"
		else
			_inst="не установлен"
		fi
		printf '\n'
		printf '%s\n' "========================================"
		printf '%s\n' "  qWDTT Router — меню управления"
		printf '%s\n' "========================================"
		printf '  Пакет:     %s\n' "$_inst"
		printf '  Архитектура: %s\n' "$(detect_arch)"
		printf '  Сервис:    %s\n' "$(service_state || true)"
		printf '  Bind:      %s\n' "$(current_bind)"
		printf '  Web UI:    %s\n' "$(ui_url)"
		printf '  Правила:   %s\n' "$(qwdtt_rules_summary)"
		printf '%s\n' "  (отдельная панель, не интерфейс KeeneticOS)"
		printf '%s\n' "========================================"
	}

	print_menu() {
		print_header
		printf '%s\n' "  1) Установить / обновить qwdtt-router"
		printf '%s\n' "  2) Показать сводку и статус"
		printf '%s\n' "  3) Запустить / перезапустить сервис"
		printf '%s\n' "  4) Остановить сервис (с откатом правил QWDTT_*)"
		printf '%s\n' "  5) Показать последние логи"
		printf '%s\n' "  6) Сменить адрес/порт Web UI (QWDTT_BIND)"
		printf '%s\n' "  7) Сбросить пароль Web UI (профили и маршруты сохраняются)"
		printf '%s\n' "  8) Откатить только сетевые правила QWDTT_*"
		printf '%s\n' "  9) Удалить пакет (сохранить конфиги и профили)"
		printf '%s\n' " 10) Полностью удалить всё (с подтверждением y/N)"
		printf '%s\n' "  0) Выход"
		printf '%s\n' "========================================"
	}

	install_self() {
		_mode=${1:-if-missing}
		[ -d /opt ] || return 0
		mkdir -p /opt/bin
		if [ "$_mode" = "if-missing" ] && [ -x "$MENU_DEST" ]; then
			return 0
		fi
		_src=""
		if [ -f "${0:-}" ]; then
			case "$0" in
				/*qwdtt-menu|/*qwdtt-menu.sh|*qwdtt-menu.sh|*qwdtt-menu)
					if [ -r "$0" ] && [ "$0" != "$MENU_DEST" ] && [ "$0" != "qwdtt-menu" ]; then
						_src=$0
					fi
					;;
			esac
		fi
		if [ -n "$_src" ]; then
			cp "$_src" "$MENU_DEST"
			chmod 755 "$MENU_DEST"
			log "меню установлено: $MENU_DEST"
			return 0
		fi
		ensure_workdir
		if try_download "$RAW_BASE/scripts/qwdtt-menu.sh" "$WORKDIR/qwdtt-menu.sh" \
			&& sh -n "$WORKDIR/qwdtt-menu.sh"; then
			cp "$WORKDIR/qwdtt-menu.sh" "$MENU_DEST"
			chmod 755 "$MENU_DEST"
			log "меню установлено: $MENU_DEST"
			return 0
		fi
		if [ "$_mode" = "force" ]; then
			log "не удалось записать $MENU_DEST (нужны curl/wget и доступ к GitHub)"
			return 1
		fi
		return 0
	}

	cmd_install() {
		ensure_workdir
		_inst=""
		if [ -f "${0:-}" ]; then
			_dir=$(dirname "$0")
			if [ -f "$_dir/install-keenetic.sh" ]; then
				_inst=$_dir/install-keenetic.sh
			fi
		fi
		if [ -z "$_inst" ]; then
			_inst=$WORKDIR/install-keenetic.sh
			if ! try_download "$RAW_BASE/scripts/install-keenetic.sh" "$_inst"; then
				die "не удалось скачать install-keenetic.sh"
			fi
			sh -n "$_inst" || die "скачанный install-keenetic.sh не прошёл проверку синтаксиса"
		fi
		log "запускаю установку / обновление..."
		sh "$_inst"
		install_self force || true
	}

	cmd_status() {
		print_header
		printf '\n'
		if [ -x "$INIT" ]; then
			"$INIT" status </dev/null || true
		else
			log "init-скрипт $INIT не найден"
		fi
		if [ -f "$ENVFILE" ]; then
			log "service.env:"
			cat "$ENVFILE"
		else
			log "файла $ENVFILE нет (по умолчанию 127.0.0.1:8787)"
		fi
		if have iptables-save; then
			log "строки iptables с QWDTT_* (свои цепочки; чужие _NDM_/t2s1/HRNEO_CONNMARK не трогаем):"
			iptables-save 2>/dev/null | grep QWDTT_ || printf '%s\n' "(нет)"
		fi
		if have ip; then
			log "ip rule (фрагмент):"
			ip rule show 2>/dev/null | grep -E 'QWDTT|25180|25090' || ip rule show 2>/dev/null | tail -n 8 || true
			log "таблица main default:"
			ip route show table main 2>/dev/null | grep default || true
		fi
		if [ -x "$MENU_DEST" ]; then
			log "локальное меню: qwdtt-menu  ($MENU_DEST)"
		fi
	}

	need_init() { [ -x "$INIT" ] || die "сервис не установлен ($INIT отсутствует). Сначала пункт 1 — установка."; }

	cmd_start() {
		need_init
		"$INIT" restart </dev/null
		"$INIT" status </dev/null || true
		log "Web UI: $(ui_url)"
	}

	cmd_stop() {
		need_init
		"$INIT" stop </dev/null
		# S99 stop already rolls back QWDTT_* ; repeat if the binary is still present.
		if [ -x "$BIN" ]; then
			"$BIN" rollback -data-dir "$DATA" </dev/null 2>/dev/null || true
		fi
		log "сервис остановлен, свои правила QWDTT_* откачены"
	}

	cmd_logs() {
		if [ ! -f "$LOG" ]; then
			log "лог $LOG ещё не создан"
			if [ -f "$LOG.1" ]; then
				log "найден предыдущий $LOG.1:"
				tail -n 40 "$LOG.1" || true
			fi
			return 0
		fi
		log "последние строки $LOG:"
		tail -n 80 "$LOG" || true
	}

	normalize_bind() {
		_in=$1
		# strip spaces
		_in=$(printf '%s' "$_in" | tr -d ' \t\r')
		[ -n "$_in" ] || return 1
		case "$_in" in
			*:*)
				_h=${_in%:*}
				_p=${_in##*:}
				;;
			*)
				_h=$_in
				_p=8787
				;;
		esac
		case "$_p" in
			[0-9]|[0-9][0-9]|[0-9][0-9][0-9]|[0-9][0-9][0-9][0-9]|[1-5][0-9][0-9][0-9][0-9]|6[0-4][0-9][0-9][0-9]|65[0-4][0-9][0-9]|655[0-2][0-9]|6553[0-5]) ;;
			*) return 1 ;;
		esac
		# IPv4, hostname-ish, or * (refuse slash and obvious junk)
		case "$_h" in
			""|*/*|*[[:space:]]*) return 1 ;;
		esac
		printf '%s:%s' "$_h" "$_p"
	}

	write_bind() {
		_bind=$1
		mkdir -p "$DATA"
		printf '# Written by qwdtt-menu. Sourced by S99qwdtt-router.\n# One-shot override: QWDTT_BIND=<ip>:8787 %s restart\nQWDTT_BIND=%s\n' "$INIT" "$_bind" > "$ENVFILE"
		chmod 600 "$ENVFILE" 2>/dev/null || true
		log "записан $ENVFILE (QWDTT_BIND=$_bind)"
	}

	cmd_bind() {
		_arg=${1:-}
		if [ -z "$_arg" ]; then
			log "текущий QWDTT_BIND=$(current_bind), Web UI: $(ui_url)"
			log "не слушайте WAN (eth3). Обычно это адрес br0 и порт 8787."
			read_tty "Новый адрес (например 192.168.10.1:8787): "
			_arg=$ans
		fi
		_norm=$(normalize_bind "$_arg") || die "некорректный адрес/порт: $_arg (ожидается IPv4 или IPv4:порт, например 192.168.10.1:8787)"
		write_bind "$_norm"
		if [ -x "$INIT" ]; then
			"$INIT" restart </dev/null || die "не удалось перезапустить сервис"
			"$INIT" status </dev/null || true
		else
			log "сервис ещё не установлен; значение сохранится и будет использовано после установки"
		fi
		log "Web UI: $(ui_url)"
	}

	cmd_reset_password() {
		need_init
		if grep -q reset-password "$INIT" 2>/dev/null; then
			"$INIT" reset-password </dev/null
		else
			log "init-скрипт без подкоманды reset-password; сбрасываю auth.json вручную"
			"$INIT" stop </dev/null || true
			rm -f "$DATA/auth.json"
			for f in "$DATA"/auth.json.tmp.*; do
				[ -f "$f" ] && rm -f "$f"
			done
			if [ -d "$DATA/backups" ]; then
				for f in "$DATA/backups"/auth.json.*; do
					[ -f "$f" ] && rm -f "$f"
				done
			fi
			"$INIT" start </dev/null
		fi
		log "пароль панели сброшен, профили и правила маршрутизации на месте"
		log "откройте $(ui_url) и задайте новый пароль"
	}

	cmd_rollback() {
		[ -x "$BIN" ] || die "бинарник $BIN не найден"
		"$BIN" rollback -data-dir "$DATA" </dev/null
		log "откачены только свои правила QWDTT_* (цепочки _NDM_*, t2s1, HRNEO_CONNMARK и таблица main не трогались)"
		qwdtt_rules_summary
		printf '\n'
	}

	cmd_uninstall() {
		if [ -x "$INIT" ]; then
			"$INIT" stop </dev/null || true
		fi
		if [ -x "$BIN" ]; then
			"$BIN" rollback -data-dir "$DATA" </dev/null 2>/dev/null || true
		fi
		if [ -x /opt/bin/opkg ]; then
			/opt/bin/opkg remove qwdtt-router </dev/null || true
		fi
		# opkg may have removed the menu because it is part of the package; put it back.
		install_self force || true
		log "пакет удалён; конфиги и профили сохранены в $DATA"
		log "повторная установка: qwdtt-menu install   или пункт 1 меню"
	}

	cmd_purge() {
		_confirm=${1:-}
		if [ "$_confirm" != "yes" ] && [ "$_confirm" != "--yes" ]; then
			if ! have_tty; then
				die "полное удаление требует подтверждения. Запустите из SSH и подтвердите y, либо: qwdtt-menu purge --yes"
			fi
			printf '%s\n' "ВНИМАНИЕ: будут удалены пакет, профили, настройки, логи, init, netfilter-хук и это меню." >&2
			printf '%s\n' "Правила QWDTT_* будут откачены. Чужие цепочки и таблица main не трогаются." >&2
			read_tty "Полностью удалить всё? введите y для подтверждения [y/N]: "
			case "$ans" in
				y|Y|yes|YES) ;;
				*) log "отменено"; return 0 ;;
			esac
		fi
		if [ -x "$INIT" ]; then
			"$INIT" stop </dev/null || true
		fi
		if [ -x "$BIN" ]; then
			"$BIN" rollback -data-dir "$DATA" </dev/null 2>/dev/null || true
		fi
		if [ -x /opt/bin/opkg ]; then
			/opt/bin/opkg remove qwdtt-router </dev/null || true
		fi
		rm -rf "$DATA"
		rm -f "$LOG" "$LOG.1" "$PIDFILE"
		rm -f "$HOOK"
		rm -f "$INIT"
		rm -f "$MENU_DEST"
		# leftover binary if opkg did not own it
		rm -f "$BIN"
		log "удалено полностью. Поставить заново:"
		printf '  %s\n' "curl -fsSL $RAW_BASE/scripts/qwdtt-menu.sh | sh"
	}

	print_help() {
		printf '%s\n' "Использование: qwdtt-menu [команда]"
		printf '%s\n' "  (без аргументов — интерактивное меню)"
		printf '%s\n' "Команды:"
		printf '%s\n' "  install          установить или обновить пакет"
		printf '%s\n' "  status           сводка, URL Web UI, сервис, правила QWDTT_*"
		printf '%s\n' "  start|restart    запустить / перезапустить сервис"
		printf '%s\n' "  stop             остановить сервис и откатить QWDTT_*"
		printf '%s\n' "  logs             последние строки /opt/var/log/qwdtt-router.log"
		printf '%s\n' "  bind [адрес]     записать QWDTT_BIND в service.env и перезапустить"
		printf '%s\n' "  reset-password   сбросить пароль Web UI (профили не удаляются)"
		printf '%s\n' "  rollback         откатить только правила QWDTT_*"
		printf '%s\n' "  uninstall        снять пакет, сохранить /opt/etc/qwdtt-router"
		printf '%s\n' "  purge [--yes]    полностью удалить всё (нужно подтверждение y/N)"
		printf '%s\n' "  help             эта справка"
	}

	run_cmd() {
		_c=$1
		shift || true
		case "$_c" in
			install|update) cmd_install ;;
			status) cmd_status ;;
			start|restart) cmd_start ;;
			stop) cmd_stop ;;
			logs) cmd_logs ;;
			bind|set-bind) cmd_bind "${1:-}" ;;
			reset-password|reset_password) cmd_reset_password ;;
			rollback) cmd_rollback ;;
			uninstall|remove) cmd_uninstall ;;
			purge) cmd_purge "${1:-}" ;;
			help|-h|--help) print_help ;;
			"") return 1 ;;
			*) die "неизвестная команда: $_c (см. qwdtt-menu help)" ;;
		esac
	}

	menu_loop() {
		if ! have_tty; then
			printf '%s\n' "qwdtt-menu: нет доступа к /dev/tty, интерактивное меню недоступно." >&2
			printf '%s\n' "Запустите из SSH-сессии:" >&2
			printf '%s\n' "  curl -fsSL $RAW_BASE/scripts/qwdtt-menu.sh | sh" >&2
			printf '%s\n' "или установите меню и вызывайте команды без TTY:" >&2
			printf '%s\n' "  qwdtt-menu status|install|uninstall|purge --yes|..." >&2
			exit 1
		fi
		install_self if-missing || true
		while :; do
			print_menu
			read_tty "Выберите пункт: "
			# trim CR just in case
			choice=$(printf '%s' "$ans" | tr -d '\r')
			printf '\n'
			case "$choice" in
				1) run_cmd install; pause_tty ;;
				2) run_cmd status; pause_tty ;;
				3) run_cmd start; pause_tty ;;
				4) run_cmd stop; pause_tty ;;
				5) run_cmd logs; pause_tty ;;
				6) run_cmd bind; pause_tty ;;
				7) run_cmd reset-password; pause_tty ;;
				8) run_cmd rollback; pause_tty ;;
				9) run_cmd uninstall; pause_tty ;;
				10) run_cmd purge; pause_tty ;;
				0|q|Q|exit) log "выход"; break ;;
				*) log "неизвестный пункт: $choice" ;;
			esac
		done
	}

	if [ "$#" -eq 0 ]; then
		menu_loop
	else
		run_cmd "$@"
	fi
}

qwdtt_menu_main "$@"
