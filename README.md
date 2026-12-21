# Price Watcher

Локальное desktop-приложение для отслеживания обычных цен Ozon и Wildberries. Переписано с Python на Go + Wails (React/Vite frontend) и использует существующую базу `prices.sqlite3` без потери истории.

## Что умеет

- список активных товаров с изображением, названием, текущей ценой, минимумом, изменением к предыдущему успешному замеру, временем последней проверки и статусом;
- добавление карточек Ozon и Wildberries по HTTPS-ссылке, включая короткие ссылки Ozon;
- карточка товара: график успешных цен, журнал попыток, проверка сейчас, ручная запись цены, снятие с отслеживания;
- история последних событий сбора;
- настройки: интервал сбора, сбор при старте, тёмная/светлая тема, импорт Netscape cookie-файла;
- локальный кеш изображений товаров: превью до 360 px по длинной стороне в JPEG (~10–40 КБ), файлы в `~/.local/share/price-watcher/image-cache` с правами `0600`, ключ — SHA-256 от URL картинки;
- фоновый режим: закрытие окна скрывает его в трей, меню трея открывает окно, запускает проверку всех товаров и завершает приложение;
- headless-команда `collect` для systemd timer.

Ozon и Wildberries загружаются через `moli` с постоянным профилем и общим cookie-файлом. Одновременно выполняется только один проход Moli: сбор сериализован на уровне приложения и файловой блокировкой.

## Зависимости

- Go (проверено на 1.27) и Wails CLI v2.17.4:
  ```sh
  go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.4
  ```
- Node.js и npm (для сборки frontend);
- `moli` в `PATH` (на этой машине `~/.local/share/soar/bin/moli`);
- Linux-библиотеки: GTK 3, WebKitGTK 4.1, Ayatana AppIndicator 3 (`webkit2gtk-4.1`, `gtk3`, `libayatana-appindicator` в Arch/CachyOS);
- для tray нужен StatusNotifier/AppIndicator host в окружении рабочего стола.

## Сборка

```sh
cd ~/price-watcher
wails build -tags webkit2_41
```

Готовый бинарник: `build/bin/price-watcher`. Тег `webkit2_41` нужен, если в системе установлен `webkit2gtk-4.1`, а не `webkit2gtk-4.0`.

Альтернативная сборка без Wails CLI (frontend должен быть уже собран в `internal/assets/dist`):

```sh
cd frontend && npm install && npm run build && cd ..
go build -tags webkit2_41 -o build/bin/price-watcher ./cmd/price-watcher
```

## Запуск

```sh
cd ~/price-watcher
./build/bin/price-watcher
```

Закрытие окна крестиком скрывает окно в трей. В меню трея: `Открыть Price Watcher`, `Проверить все товары`, строка последнего статуса, `Выйти`. `Выйти` останавливает планировщик, дожидается активного сбора с ограниченным тайм-аутом и закрывает базу.

## Headless CLI

Тот же бинарник поддерживает команды:

```sh
./build/bin/price-watcher collect
./build/bin/price-watcher add 'https://www.ozon.ru/product/...'
./build/bin/price-watcher list
./build/bin/price-watcher remove wb:481598064
./build/bin/price-watcher record ozon:1724849768 600
./build/bin/price-watcher report ozon:1724849768
./build/bin/price-watcher import-cookies "$HOME/Downloads/market-cookies.txt"
```

База выбирается по `PRICE_WATCHER_DB`, иначе ищется `prices.sqlite3` в текущем каталоге, рядом с бинарником, в `../../prices.sqlite3` от бинарника или в `~/price-watcher/prices.sqlite3`.

Старые `price-watcher.service` и `price-watcher.timer` оставлены без изменений и продолжают запускать Python-скрипт. После проверки desktop-режима можно переключить `ExecStart` в `~/.config/systemd/user/price-watcher.service` на:

```ini
ExecStart=%h/price-watcher/build/bin/price-watcher collect
```

## Данные, cookies и миграция

- База: `~/price-watcher/prices.sqlite3` (существующие товары и история сохраняются).
- Профиль Moli, cookies, настройки, иконка трея, кеш изображений (`image-cache/`) и резервные копии: `$XDG_DATA_HOME/price-watcher/` (обычно `~/.local/share/price-watcher/`).
- В базе хранится только URL картинки (`products.image_url`); сам файл скачивается один раз, сжимается и кладётся в локальный кеш, а UI получает его как data URL. Если картинка ещё не в кеше, она лениво скачивается при показе товара; при ошибке используется прямая ссылка на CDN. Поскольку ключ кеша — URL, при смене URL на CDN картинка скачается заново.
- Права: каталог данных и профиль Moli `0700`, cookie-файл, lock-файл и файлы резервных копий `0600`.
- Перед первой миграцией схемы автоматически создаётся копия базы в `~/.local/share/price-watcher/backups/prices-<timestamp>.sqlite3`. Оригинал не удаляется и не перезаписывается.
- Миграция идемпотентна и версионируется через `PRAGMA user_version`. В `products` добавляются `marketplace`, `image_url`, `created_at`; старые записи сохраняются.
- Удаление товара логическое: история остаётся, товар скрывается из активного списка; повторное добавление той же ссылки возвращает его в отслеживание.
- Цены хранятся в копейках (`INTEGER`), время — Unix timestamp (`REAL`).
- Ручная цена получает статус `manual`. Ошибки загрузки, HTTP и нераспознанной цены сохраняются как попытки и не останавливают сбор остальных товаров.

Cookies могут давать доступ к аккаунту: используй только собственный экспорт Netscape cookie-файла и не публикуй файлы профиля. Импорт заменяет текущий cookie-файл Moli атомарно.

## Desktop-файл и иконка (Linux)

```sh
mkdir -p ~/.local/share/applications ~/.local/share/icons/hicolor/512x512/apps
cp ~/price-watcher/packaging/price-watcher.desktop ~/.local/share/applications/
cp ~/price-watcher/build/appicon.png ~/.local/share/icons/hicolor/512x512/apps/price-watcher.png
update-desktop-database ~/.local/share/applications 2>/dev/null || true
```

Если проект лежит не в `~/price-watcher`, поправь путь в `Exec=` у desktop-файла.

## Тесты

```sh
go test -tags webkit2_41 ./...
```

Тесты не обращаются к живым Ozon/Wildberries/Moli: используются локальные HTML-fixtures и mock-раннеры. Есть unit-тесты парсинга ссылок и цен, JSON-LD Ozon, старой/новой разметки Wildberries, названия и `og:image`, миграции старой SQLite-базы, логического удаления и реактивации, статистики current/minimum/previous, cookies и прав доступа, запрета параллельного сбора, планировщика и интеграционная проверка на копии существующей базы.

## Troubleshooting

- `Package webkit2gtk-4.0 was not found` — собирай с `-tags webkit2_41`.
- `Команда moli недоступна` — добавь `moli` в `PATH` (для systemd user-сервиса путь можно задать через `Environment=PATH=...`).
- `Тайм-аут Moli`, `HTTP 403/498`, `Обычная цена не распознана` — сохраняются как статус попытки; проверь сеть, cookies и доступность карточки.
- Нет иконки в трее — проверь, что StatusNotifier/AppIndicator host запущен и `libayatana-appindicator` установлен.
- Если карточка не отдала название или `og:image`, они дозаполнятся при следующем успешном сборе (URL изображения хранится в SQLite, сами картинки — только в `image-cache`).
