import argparse
from collections import defaultdict
from contextlib import closing
from datetime import datetime
from decimal import Decimal
import fcntl
from html import unescape
import json
import os
from pathlib import Path
import re
import sqlite3
from statistics import median
import subprocess
import sys
import tempfile
from urllib.parse import urlsplit


ROOT = Path(__file__).resolve().parent
DAYS = ('Пн', 'Вт', 'Ср', 'Чт', 'Пт', 'Сб', 'Вс')
AMOUNT = r'[0-9]+(?:[ \u00a0\u202f][0-9]{3})*(?:[,.][0-9]{1,2})?'
JSONLD = r'<script[^>]*application/ld\+json[^>]*>(.*?)</script>'
WB_PRICE = r'productLinePriceNow[^"]*"[^>]*>\s*<span>\s*([^<]+?)\s*</span>'
WB_FINAL = r'data-testid="product-price-final"[^>]*>\s*([^<]+?)\s*<'
WB_NAME = r'<h2[^>]*productTitle[^>]*>(.*?)</h2>'
WB_TITLE = r'<meta[^>]*property=["\']og:title["\'][^>]*>'
OG_CONTENT = r'content=["\']([^"\']+)["\']'
HTML_TITLE = r'<title[^>]*>(.*?)</title>'
# Новый фронт WB использует Web Locks API, которого нет в fetch-движке Moli.
LOCKS_POLYFILL = (
    'if(!navigator.locks){let t=Promise.resolve();'
    'Object.defineProperty(navigator,"locks",{configurable:true,value:{request(n,o,c){'
    'if(typeof o==="function"){c=o;o={}}'
    'const r=t.then(()=>c({name:n,mode:(o&&o.mode)||"exclusive"}));'
    't=r.catch(()=>{});return r}}})}'
)


def product(url):
    parts = urlsplit(url)
    host = parts.netloc.lower()
    if parts.scheme != 'https':
        raise ValueError('Нужна HTTPS-ссылка на товар.')
    if host in ('ozon.ru', 'www.ozon.ru'):
        match = re.fullmatch(r'/product/(?:[^/]+-)?([0-9]+)/?', parts.path)
        if match:
            return f'ozon:{match[1]}', f'https://www.ozon.ru{parts.path}'
        if re.fullmatch(r'/t/[A-Za-z0-9]+/?', parts.path):
            return None, f'https://{host}{parts.path}'
    if host in ('wildberries.ru', 'www.wildberries.ru'):
        match = re.fullmatch(r'/catalog/([0-9]+)/detail\.aspx', parts.path)
        if match:
            return f'wb:{match[1]}', f'https://www.wildberries.ru{parts.path}'
    raise ValueError('Нужна ссылка на карточку Ozon или Wildberries.')


def fetch(url):
    data_dir = Path(os.environ.get('XDG_DATA_HOME', Path.home() / '.local/share')) / 'price-watcher'
    profile_dir = data_dir / 'moli-profile'
    cookie_file = data_dir / 'moli-cookies.txt'
    lock_file = data_dir / 'moli.lock'
    try:
        data_dir.mkdir(parents=True, exist_ok=True, mode=0o700)
        data_dir.chmod(0o700)
        profile_dir.mkdir(exist_ok=True, mode=0o700)
        profile_dir.chmod(0o700)
    except OSError:
        return {}, 'Не удалось подготовить постоянный профиль Moli и cookies'
    try:
        lock_fd = os.open(lock_file, os.O_CREAT | os.O_RDWR, 0o600)
        with os.fdopen(lock_fd, 'a') as lock:
            os.fchmod(lock.fileno(), 0o600)
            fcntl.flock(lock, fcntl.LOCK_EX)
            if cookie_file.exists():
                cookie_file.chmod(0o600)
            # WB рендерит цену силами JS после domcontentloaded.
            wildberries = 'wildberries.ru' in url
            wait = 'domcontentloaded'
            command = [
                'moli', 'fetch', '--block-private-networks', '--profile-dir', str(profile_dir),
                '--cookie-jar', str(cookie_file), '--dump', 'json', '--wait', wait,
            ]
            if wildberries:
                command.extend([
                    '--document-start-script', LOCKS_POLYFILL,
                    '--delay-ms', '3000', '--timeout-ms', '30000',
                ])
            if cookie_file.exists():
                command.extend(['--cookie-file', str(cookie_file)])
            command.append(url)
            result = subprocess.run(
                command,
                capture_output=True, text=True, timeout=40, check=True, umask=0o077,
            )
        return json.loads(result.stdout), None
    except subprocess.TimeoutExpired:
        return {}, 'Тайм-аут Moli'
    except FileNotFoundError:
        return {}, 'Команда moli недоступна'
    except (subprocess.CalledProcessError, ValueError):
        return {}, 'Не удалось загрузить страницу через Moli'


def import_cookies(source):
    data_dir = Path(os.environ.get('XDG_DATA_HOME', Path.home() / '.local/share')) / 'price-watcher'
    cookie_file = data_dir / 'moli-cookies.txt'
    lock_file = data_dir / 'moli.lock'
    source = Path(source).expanduser().resolve()
    data_dir.mkdir(parents=True, exist_ok=True, mode=0o700)
    data_dir.chmod(0o700)
    if source == cookie_file.resolve():
        raise ValueError('Выбери экспорт cookie-файла, а не текущий файл Moli.')
    contents = source.read_bytes()
    if not contents.strip():
        raise ValueError('Cookie-файл пустой.')
    temporary_file = None
    try:
        lock_fd = os.open(lock_file, os.O_CREAT | os.O_RDWR, 0o600)
        with os.fdopen(lock_fd, 'a') as lock:
            os.fchmod(lock.fileno(), 0o600)
            fcntl.flock(lock, fcntl.LOCK_EX)
            with tempfile.NamedTemporaryFile(dir=data_dir, prefix='.cookies-', delete=False) as temporary:
                temporary_file = Path(temporary.name)
                temporary.write(contents)
            temporary_file.chmod(0o600)
            os.replace(temporary_file, cookie_file)
        print('Cookies импортированы. Следующие замеры будут использовать эту сессию.')
    finally:
        if temporary_file and temporary_file.exists():
            temporary_file.unlink()


def kopecks(amount):
    if not re.fullmatch(AMOUNT, amount):
        raise ValueError('Укажи цену в рублях, например 600 или 599,90.')
    cents = int(Decimal(re.sub(r'\s', '', amount).replace(',', '.')) * 100)
    if not 0 < cents < 10**12:
        raise ValueError('Цена вне допустимого диапазона.')
    return cents


def ordinary_price(key, html):
    if key.startswith('ozon:'):
        # Ozon кладёт обычную цену (без Ozon Карты) в JSON-LD карточки.
        for block in re.findall(JSONLD, html, re.S):
            try:
                data = json.loads(block)
            except ValueError:
                continue
            offers = data.get('offers') if isinstance(data, dict) else None
            if isinstance(offers, dict) and offers.get('price') and offers.get('priceCurrency') == 'RUB':
                return kopecks(str(offers['price']))
        return None
    # WB: новая вёрстка кладёт обычную цену в product-price-final,
    # старая — в productLinePriceNow (без WB Кошелька).
    for pattern in (WB_FINAL, WB_PRICE):
        match = re.search(pattern, html)
        if not match:
            continue
        try:
            text = unescape(re.sub(r'<[^>]+>', '', match[1])).replace('₽', '').strip()
            return kopecks(text)
        except ValueError:
            continue
    return None


def product_name(key, html):
    if key.startswith('ozon:'):
        for block in re.findall(JSONLD, html, re.S):
            try:
                data = json.loads(block)
            except ValueError:
                continue
            if isinstance(data, dict) and data.get('@type') == 'Product' and data.get('name'):
                return str(data['name']).strip() or None
        return None
    match = re.search(WB_TITLE, html)
    content = re.search(OG_CONTENT, match.group(0)) if match else None
    name = unescape(content[1]).strip() if content else ''
    if name and 'широкий ассортимент товаров' not in name:
        return name
    h2 = re.search(WB_NAME, html, re.S)
    if h2:
        name = unescape(re.sub(r'\s+', ' ', re.sub(r'<[^>]+>', '', h2[1]))).strip()
        if name:
            return name
    title = re.search(HTML_TITLE, html, re.S)
    name = unescape(re.sub(r'\s+', ' ', title[1])).strip() if title else ''
    return name.split(' купить за ')[0].strip() or None


def measurement(key, page, error):
    if error:
        return None, error
    if page.get('status') != 200:
        return None, f"HTTP {page.get('status', '?')}"
    try:
        actual, _ = product(page.get('final_url') or '')
    except ValueError:
        actual = None
    if actual != key:
        return None, 'Открылась другая страница'
    price = ordinary_price(key, page.get('html') or '')
    return (price, 'auto') if price else (None, 'Обычная цена не распознана')


def save(db, key, price, status, name=None):
    with db:
        if name:
            db.execute('UPDATE products SET name = ? WHERE id = ?', (name, key))
        db.execute('INSERT INTO samples VALUES (?, ?, ?, ?)',
                   (key, datetime.now().timestamp(), price, status))
    print(f'{key}: {money(price) if price is not None else status}')


def money(price):
    return f'{price / 100:.2f}'.replace('.', ',') + ' ₽'


def label(key, name):
    return f'{name} ({key})' if name else key


def weekday_prices(samples):
    dates = defaultdict(list)
    for time, price in samples:
        dates[time.date()].append(price)
    weekdays = defaultdict(list)
    for day, prices in dates.items():
        weekdays[day.weekday()].append(median(prices))
    return [(day, median(prices), len(prices)) for day, prices in weekdays.items()]


def report(key, name, rows):
    print(label(key, name))
    if rows:
        time, price, status = rows[-1]
        print(f'Последняя попытка: {time:%d.%m.%Y %H:%M} — {status}')
    samples = [(time, price) for time, price, _ in rows if price is not None]
    if not samples:
        print('Успешных замеров пока нет.')
        return
    time, price = samples[-1]
    print(f'Последняя цена: {money(price)} ({time:%d.%m.%Y %H:%M})')
    time, price = min(samples, key=lambda sample: sample[1])
    print(f'Минимум: {money(price)} ({time:%d.%m.%Y %H:%M})')
    print('По дням недели (медиана дневных цен, от меньшей к большей):')
    for day, price, count in sorted(weekday_prices(samples), key=lambda row: row[1]):
        print(f'  {DAYS[day]}: {money(price)} — дней с замерами: {count}')


def plot(key, rows, output, name=''):
    from matplotlib.backends.backend_agg import FigureCanvasAgg
    from matplotlib.figure import Figure

    samples = [(time, price) for time, price, _ in rows if price is not None]
    if not samples:
        raise ValueError('Нет успешных замеров для графика.')
    time, price = min(samples, key=lambda sample: sample[1])
    figure = Figure(figsize=(10, 4), layout='constrained')
    FigureCanvasAgg(figure)
    axes = figure.subplots()
    # Separate points keep outages and failed checks from looking like measured prices.
    axes.plot([time for time, _ in samples], [price / 100 for _, price in samples], '.')
    axes.scatter([time], [price / 100], color='red', label=f'Минимум: {money(price)}')
    axes.set(title=label(key, name), ylabel='Цена, ₽', xlabel='Дата и местное время')
    axes.grid(alpha=0.25)
    axes.legend()
    figure.autofmt_xdate()
    figure.savefig(output, format='png', dpi=150)
    print(output)


def migrate(db):
    db.executescript('''
        CREATE TABLE IF NOT EXISTS products (id TEXT PRIMARY KEY, url TEXT NOT NULL, name TEXT NOT NULL DEFAULT '');
        CREATE TABLE IF NOT EXISTS removed_products (id TEXT PRIMARY KEY);
        CREATE TABLE IF NOT EXISTS samples (
            product TEXT NOT NULL, time REAL NOT NULL, price INTEGER, status TEXT NOT NULL
        );
        CREATE INDEX IF NOT EXISTS samples_product_time ON samples(product, time);
    ''')
    if 'name' in {row[1] for row in db.execute('PRAGMA table_info(products)')}:
        return
    with db:
        db.execute("ALTER TABLE products ADD COLUMN name TEXT NOT NULL DEFAULT ''")
    for key, url in db.execute('SELECT id, url FROM products').fetchall():
        page, error = fetch(url)
        if error or page.get('status') != 200:
            continue
        name = product_name(key, page.get('html') or '')
        if name:
            with db:
                db.execute('UPDATE products SET name = ? WHERE id = ?', (name, key))


def run(db, args):
    if args.command == 'add':
        key, url = product(args.url)
        page, error = fetch(url)
        if key is None:
            if error:
                raise ValueError(f'{error}. Попробуй полную ссылку на товар.')
            key, url = product(page.get('final_url') or url)
            if key is None or not key.startswith('ozon:'):
                raise ValueError('Не удалось раскрыть короткую ссылку Ozon. Нужна полная ссылка.')
        with db:
            db.execute('INSERT OR IGNORE INTO products (id, url) VALUES (?, ?)', (key, url))
            db.execute('DELETE FROM removed_products WHERE id = ?', (key,))
        ok = not error and page.get('status') == 200
        save(db, key, *measurement(key, page, error), name=product_name(key, page.get('html') or '') if ok else None)
        return

    products = db.execute('SELECT id, url, name FROM products ORDER BY id').fetchall()
    removed = {key for key, in db.execute('SELECT id FROM removed_products')}
    if args.command == 'list':
        for key, url, name in products:
            if key not in removed:
                print(f'{key}  {name or "—"}  {url}')
        return
    if args.command == 'collect':
        for key, url, _ in products:
            if key not in removed:
                page, error = fetch(url)
                ok = not error and page.get('status') == 200
                name = product_name(key, page.get('html') or '') if ok else None
                save(db, key, *measurement(key, page, error), name=name)
        return
    product_names = {key: name for key, _, name in products}
    if args.id not in product_names:
        raise ValueError('Товар не добавлен. Список товаров: list.')
    if args.command == 'remove':
        with db:
            db.execute('INSERT OR IGNORE INTO removed_products VALUES (?)', (args.id,))
        print(f'{args.id}: снят с отслеживания, история сохранена')
        return
    if args.command == 'record':
        save(db, args.id, kopecks(args.price), 'manual')
        return
    rows = [(datetime.fromtimestamp(time), price, status) for time, price, status in db.execute(
        'SELECT time, price, status FROM samples WHERE product = ? ORDER BY time, rowid', (args.id,)
    )]
    if args.command == 'report':
        report(args.id, product_names[args.id], rows)
    else:
        plot(args.id, rows, args.output, product_names[args.id])


def main():
    parser = argparse.ArgumentParser(description='История обычных цен Ozon и Wildberries')
    commands = parser.add_subparsers(dest='command', required=True)
    commands.add_parser('add', help='Добавить товар и сразу попробовать снять цену').add_argument('url')
    commands.add_parser('list', help='Показать отслеживаемые товары')
    commands.add_parser('remove', help='Снять товар с отслеживания и сохранить историю').add_argument('id')
    commands.add_parser('collect', help='Попробовать снять цены всех товаров')
    commands.add_parser('import-cookies', help='Импортировать собственный Netscape cookie-файл').add_argument('file')
    commands.add_parser('report', help='Показать статистику товара').add_argument('id')
    graph = commands.add_parser('plot', help='Сохранить график товара в PNG')
    graph.add_argument('id')
    graph.add_argument('output', type=Path)
    manual = commands.add_parser('record', help='Записать обычную цену вручную')
    manual.add_argument('id')
    manual.add_argument('price')
    args = parser.parse_args()
    try:
        if args.command == 'import-cookies':
            import_cookies(args.file)
            return 0
        with closing(sqlite3.connect(os.environ.get('PRICE_WATCHER_DB', ROOT / 'prices.sqlite3'))) as db:
            migrate(db)
            run(db, args)
    except (ValueError, OSError, sqlite3.Error, ImportError) as error:
        print(error, file=sys.stderr)
        return 1
    return 0


if __name__ == '__main__':
    sys.exit(main())
