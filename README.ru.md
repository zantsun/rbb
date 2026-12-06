<div align="center">

# Rust Big Brother

Лёгкий десктопный клиент под Windows для администрирования серверов **Rust** по WebRCON.

[![Release](https://img.shields.io/github/v/release/zantsun/rbb?include_prereleases)](https://github.com/zantsun/rbb/releases)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)
![Platform](https://img.shields.io/badge/platform-Windows%2010%2F11-0078d6)

[English](README.md) · Русский

<img src="docs/screenshot.png" alt="Rust Big Brother — вкладка «Игроки»" width="900">

</div>

## Возможности

- **Консоль** с автодополнением команд, пресетами и поиском по всей истории логов
- **Чат** в реальном времени, сообщения от имени сервера, подсветка по слову / SteamID / нику
- **Игроки**: онлайн и все когда-либо заходившие, VAC / game-баны и страна из Steam, команда (teaminfo), цветные метки и заметки
- **Баны и муты** со сроком и причиной, превью команды перед отправкой, снятие в одном месте
- **Шаблоны команд** под ванильный Rust, oxide или ваши плагины
- **Несколько серверов** с переключением в один клик; логи и игроки хранятся по каждому серверу
- **Трей, автозапуск, уведомления**; интерфейс на русском и английском

## Скачать

Скачайте `rbb.exe` из [последнего релиза](https://github.com/zantsun/rbb/releases) и запустите — установка не нужна.
Нужна Windows 10/11 с WebView2 (в современных системах уже есть).

Данные лежат в `%AppData%\RustBigBrother\`. RCON-пароли хранятся в `config.json` в открытом виде — не давайте доступ к этой папке; ключ Steam Web API хранится в защищённом хранилище Windows (DPAPI).

## Сборка из исходников

Нужны [Go 1.27+](https://go.dev/dl/), [Node.js 20+](https://nodejs.org/) и Wails CLI.

```sh
go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.1
git clone https://github.com/zantsun/rbb.git && cd rbb
wails build -platform windows/amd64 -o rbb.exe   # → build/bin/rbb.exe
```

Или только через Docker (работает и на Linux/macOS):

```sh
DOCKER_BUILDKIT=1 docker build --target export --output type=local,dest=./dist-win -f Dockerfile.windows .
```

Разработка: `wails dev` — hot reload, `go test ./...` — тесты, `go run ./cmd/rbb` — поток консоли и чата без GUI.

## Поддержка

Если проект полезен — поставьте ⭐, так его проще найти другим.
<!-- Здесь появится ссылка на донат. -->

## Участие

Issues и pull request'ы приветствуются. К баг-репорту приложите crashreport из *Настройки → Приложение → Диагностика*: он санитизирован, без адресов, паролей и IP.

## Контрибьюторы

<a href="https://github.com/zantsun/rbb/graphs/contributors">
  <img src="https://contrib.rocks/image?repo=zantsun/rbb" alt="Контрибьюторы">
</a>

## Лицензия

[MIT](LICENSE)
