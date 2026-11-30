# Сборка

Требуется Go 1.26+ (на сборочной машине проверялось с Go 1.27). `CGO_ENABLED=0`, статический бинарник.

## Локально (Linux amd64)

```sh
go test -v -count=1 ./...
go vet ./...
CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o /tmp/qwdtt-build/qwdtt-router-linux-amd64 ./cmd/qwdtt-router
```

Запуск без роутера (API и UI, без живого туннеля):

```sh
export QWDTT_DATA_DIR="$PWD/tmp-data"
go run ./cmd/qwdtt-router serve -data-dir "$QWDTT_DATA_DIR" -bind 127.0.0.1:8787
# открыть http://127.0.0.1:8787
```

Подкоманды: `serve` (по умолчанию), `netfilter-restore`, `rollback`, `version`.

## Кросс-сборка и Entware .ipk

```sh
scripts/build-ipk.sh
# артефакты в /tmp/qwdtt-ipk (не коммитить):
#   qwdtt-router_*_mipsel-3.4_kn.ipk   # KN-1913, GOMIPS=softfloat
#   qwdtt-router_*_armv7-3.2.ipk       # GOARM=7
#   qwdtt-router_*_aarch64-3.10.ipk
#   SHA256SUMS
```

Формат пакета — классический opkg: `ar` из `debian-binary` (`2.0`), `control.tar.gz`, `data.tar.gz`. Полезные файлы только под `/opt`.

CI (`.github/workflows/ci.yml`) прогоняет `go vet`, `go test` и сборку `.ipk`; на тегах `v*` публикует GitHub Release.
