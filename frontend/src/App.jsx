import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { api, errorText, EventsOn, BrowserOpenURL } from './api'

const NAV = [
  { id: 'products', label: 'Товары' },
  { id: 'activity', label: 'История' },
  { id: 'settings', label: 'Настройки' },
]

function formatPrice(cents) {
  if (cents === null || cents === undefined) return '—'
  const value = cents / 100
  return `${new Intl.NumberFormat('ru-RU', {
    minimumFractionDigits: cents % 100 === 0 ? 0 : 2,
    maximumFractionDigits: 2,
  }).format(value)} ₽`
}

function formatPriceShort(cents) {
  if (cents === null || cents === undefined) return '—'
  const value = Math.round(cents / 100)
  return `${new Intl.NumberFormat('ru-RU', { maximumFractionDigits: 0 }).format(value)} ₽`
}

function formatDate(ts) {
  if (!ts) return '—'
  return new Date(ts * 1000).toLocaleString('ru-RU', {
    day: '2-digit',
    month: '2-digit',
    year: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  })
}

function formatShortDate(ts) {
  return new Date(ts * 1000).toLocaleDateString('ru-RU', { day: '2-digit', month: '2-digit', year: '2-digit' })
}

function marketplaceLabel(value, id = '') {
  const market = value || (id.startsWith('ozon:') ? 'ozon' : id.startsWith('wb:') ? 'wb' : '')
  if (market === 'ozon') return 'Ozon'
  if (market === 'wb') return 'Wildberries'
  return '—'
}

function statusLabel(status) {
  if (!status) return '—'
  if (status === 'auto') return 'Цена получена'
  if (status === 'manual') return 'Ручная запись'
  return status
}

function isErrorStatus(status) {
  return Boolean(status) && status !== 'auto' && status !== 'manual'
}

function priceChange(current, previous) {
  if (!current || !previous) return null
  return current.cents - previous.cents
}

function ChangeValue({ current, previous }) {
  const diff = priceChange(current, previous)
  if (diff === null) return <span className="muted">—</span>
  if (diff === 0) return <span className="muted">без изменений</span>
  const absolute = formatPrice(Math.abs(diff))
  if (diff < 0) return <span className="change-down">↓ {absolute}</span>
  return <span className="change-up">↑ {absolute}</span>
}

function ProductImage({ id, imageUrl, alt, size = 'md' }) {
  const [src, setSrc] = useState('')
  const [failed, setFailed] = useState(false)
  useEffect(() => {
    let active = true
    setFailed(false)
    setSrc('')
    if (!id || !imageUrl) return undefined
    api
      .getProductImage(id)
      .then((dataUrl) => {
        if (active) setSrc(dataUrl || imageUrl)
      })
      .catch(() => {
        if (active) setSrc(imageUrl)
      })
    return () => {
      active = false
    }
  }, [id, imageUrl])
  if (!imageUrl || failed) {
    return (
      <div className={`thumb thumb-${size} thumb-placeholder`} aria-hidden="true">
        Нет фото
      </div>
    )
  }
  if (!src) {
    return (
      <div className={`thumb thumb-${size} thumb-placeholder`} aria-hidden="true">
        …
      </div>
    )
  }
  return (
    <img
      className={`thumb thumb-${size}`}
      src={src}
      alt={alt || 'Изображение товара'}
      loading="lazy"
      onError={() => setFailed(true)}
    />
  )
}

function LoadingBlock({ text = 'Загрузка…' }) {
  return <div className="state-block">{text}</div>
}

function ErrorBlock({ message, onRetry }) {
  if (!message) return null
  return (
    <div className="error-block" role="alert">
      <span>{message}</span>
      {onRetry && (
        <button type="button" className="btn btn-small" onClick={onRetry}>
          Повторить
        </button>
      )}
    </div>
  )
}

function PriceChart({ samples }) {
  const points = useMemo(
    () => (samples || []).filter((sample) => sample.price !== null && sample.price !== undefined),
    [samples],
  )
  if (points.length === 0) {
    return <div className="empty-inline">Успешных замеров пока нет — график появится после первого успешного замера.</div>
  }
  const width = 720
  const height = 260
  const pad = { left: 74, right: 20, top: 18, bottom: 38 }
  const xs = points.map((p) => p.time)
  const ys = points.map((p) => p.price)
  let minY = Math.min(...ys)
  let maxY = Math.max(...ys)
  if (minY === maxY) {
    const spread = Math.max(minY * 0.05, 100)
    minY -= spread
    maxY += spread
  } else {
    const spread = (maxY - minY) * 0.08
    minY -= spread
    maxY += spread
  }
  const minX = Math.min(...xs)
  const maxX = Math.max(...xs)
  const plotWidth = width - pad.left - pad.right
  const plotHeight = height - pad.top - pad.bottom
  const x = (value) =>
    maxX === minX ? pad.left + plotWidth / 2 : pad.left + ((value - minX) / (maxX - minX)) * plotWidth
  const y = (value) => pad.top + ((maxY - value) / (maxY - minY)) * plotHeight
  const minPoint = points.reduce((best, point) => (point.price < best.price ? point : best), points[0])
  const yTicks = Array.from({ length: 5 }, (_, index) => minY + ((maxY - minY) * index) / 4)
  const linePath =
    points.length > 1
      ? points.map((point, index) => `${index === 0 ? 'M' : 'L'} ${x(point.time).toFixed(1)} ${y(point.price).toFixed(1)}`).join(' ')
      : null

  return (
    <svg className="chart" viewBox={`0 0 ${width} ${height}`} role="img" aria-label="График успешных замеров цены">
      <title>История успешных цен</title>
      {yTicks.map((tick) => (
        <g key={tick}>
          <line x1={pad.left} x2={width - pad.right} y1={y(tick)} y2={y(tick)} className="chart-grid" />
          <text x={pad.left - 10} y={y(tick) + 4} textAnchor="end" className="chart-label">
            {formatPriceShort(tick)}
          </text>
        </g>
      ))}
      <line x1={pad.left} x2={pad.left} y1={pad.top} y2={height - pad.bottom} className="chart-axis" />
      <line x1={pad.left} x2={width - pad.right} y1={height - pad.bottom} y2={height - pad.bottom} className="chart-axis" />
      {linePath && <path d={linePath} className="chart-line" />}
      {points.map((point, index) => (
        <circle
          key={`${point.time}-${index}`}
          cx={x(point.time)}
          cy={y(point.price)}
          r={point.time === minPoint.time && point.price === minPoint.price ? 5.5 : 4}
          className={point.time === minPoint.time && point.price === minPoint.price ? 'chart-dot-min' : 'chart-dot'}
        >
          <title>{`${formatDate(point.time)} — ${formatPrice(point.price)}`}</title>
        </circle>
      ))}
      <text x={pad.left} y={height - 10} className="chart-label">
        {formatShortDate(minX)}
      </text>
      {maxX !== minX && (
        <text x={width - pad.right} y={height - 10} textAnchor="end" className="chart-label">
          {formatShortDate(maxX)}
        </text>
      )}
    </svg>
  )
}

function initialTheme() {
  const saved = localStorage.getItem('price-watcher-theme')
  if (saved === 'light' || saved === 'dark') return saved
  return window.matchMedia?.('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'
}

const DEFAULT_ROUTE = { tab: 'products', selectedId: null }

function normalizeRoute(state) {
  if (!state || state.priceWatcherRoute !== true) return DEFAULT_ROUTE
  const tab = NAV.some((item) => item.id === state.tab) ? state.tab : DEFAULT_ROUTE.tab
  const selectedId =
    tab === 'products' && typeof state.selectedId === 'string' && state.selectedId ? state.selectedId : null
  return { tab, selectedId }
}

function routeState(route) {
  return { priceWatcherRoute: true, tab: route.tab, selectedId: route.selectedId }
}

function App() {
  const [theme, setTheme] = useState(initialTheme)
  const [route, setRoute] = useState(() => normalizeRoute(window.history.state))
  const { tab, selectedId } = route
  const [products, setProducts] = useState([])
  const [productsLoading, setProductsLoading] = useState(true)
  const [productsError, setProductsError] = useState('')

  const [detailProduct, setDetailProduct] = useState(null)
  const [detailSamples, setDetailSamples] = useState([])
  const [detailLoading, setDetailLoading] = useState(false)
  const [detailError, setDetailError] = useState('')
  const [detailBusy, setDetailBusy] = useState('')
  const [manualPrice, setManualPrice] = useState('')
  const [manualError, setManualError] = useState('')

  const [activity, setActivity] = useState([])
  const [activityLoading, setActivityLoading] = useState(false)
  const [activityError, setActivityError] = useState('')

  const [settings, setSettings] = useState(null)
  const [settingsLoading, setSettingsLoading] = useState(false)
  const [settingsError, setSettingsError] = useState('')
  const [settingsSaved, setSettingsSaved] = useState('')
  const [intervalMinutes, setIntervalMinutes] = useState('60')
  const [requestDelaySeconds, setRequestDelaySeconds] = useState('5')
  const [collectOnStart, setCollectOnStart] = useState(false)
  const [cookiePath, setCookiePath] = useState('')
  const [cookieMessage, setCookieMessage] = useState('')
  const [cookieError, setCookieError] = useState('')

  const [status, setStatus] = useState(null)
  const [globalError, setGlobalError] = useState('')

  const [addOpen, setAddOpen] = useState(false)
  const [addUrl, setAddUrl] = useState('')
  const [addLoading, setAddLoading] = useState(false)
  const [addError, setAddError] = useState('')
  const addInputRef = useRef(null)

  const selectedRef = useRef(null)
  const tabRef = useRef(tab)
  const routeRef = useRef(route)
  selectedRef.current = selectedId
  tabRef.current = tab
  routeRef.current = route

  const navigate = useCallback((next, replace = false) => {
    const normalized = normalizeRoute(routeState(next))
    const current = routeRef.current
    if (normalized.tab === current.tab && normalized.selectedId === current.selectedId) return
    routeRef.current = normalized
    setRoute(normalized)
    window.history[replace ? 'replaceState' : 'pushState'](routeState(normalized), '')
  }, [])

  useEffect(() => {
    if (window.history.state?.priceWatcherRoute !== true) {
      window.history.replaceState(routeState(routeRef.current), '')
    }
    const onPopState = (event) => {
      const next = normalizeRoute(event.state)
      routeRef.current = next
      setRoute(next)
    }
    window.addEventListener('popstate', onPopState)
    return () => window.removeEventListener('popstate', onPopState)
  }, [])

  useEffect(() => {
    const onMouseDown = (event) => {
      if (event.button === 3 || event.button === 4) event.preventDefault()
    }
    const onMouseUp = (event) => {
      if (event.button !== 3 && event.button !== 4) return
      event.preventDefault()
      if (event.button === 3) window.history.back()
      else window.history.forward()
    }
    window.addEventListener('mousedown', onMouseDown)
    window.addEventListener('mouseup', onMouseUp)
    return () => {
      window.removeEventListener('mousedown', onMouseDown)
      window.removeEventListener('mouseup', onMouseUp)
    }
  }, [])

  const loadProducts = useCallback(async (silent = false) => {
    if (!silent) setProductsLoading(true)
    try {
      const list = await api.listProducts()
      setProducts(list || [])
      setProductsError('')
    } catch (error) {
      setProductsError(errorText(error))
    } finally {
      if (!silent) setProductsLoading(false)
    }
  }, [])

  const loadStatus = useCallback(async () => {
    try {
      const value = await api.getCollectionStatus()
      setStatus(value)
    } catch {
      // статус не критичен для работы экрана
    }
  }, [])

  const loadDetail = useCallback(async (id, silent = false) => {
    if (!id) return
    if (!silent) {
      setDetailLoading(true)
      setDetailProduct(null)
      setDetailSamples([])
      setManualError('')
    }
    try {
      const [product, samples] = await Promise.all([api.getProduct(id), api.getSamples(id, 'all')])
      if (selectedRef.current !== id) return
      setDetailProduct(product)
      setDetailSamples(samples || [])
      setDetailError('')
    } catch (error) {
      if (selectedRef.current === id) setDetailError(errorText(error))
    } finally {
      if (!silent) setDetailLoading(false)
    }
  }, [])

  const loadActivity = useCallback(async () => {
    setActivityLoading(true)
    try {
      const list = await api.getActivity(100)
      setActivity(list || [])
      setActivityError('')
    } catch (error) {
      setActivityError(errorText(error))
    } finally {
      setActivityLoading(false)
    }
  }, [])

  const loadSettings = useCallback(async () => {
    setSettingsLoading(true)
    try {
      const value = await api.getSettings()
      setSettings(value)
      setIntervalMinutes(String(value.intervalMinutes))
      setRequestDelaySeconds(String(value.requestDelaySeconds ?? 5))
      setCollectOnStart(Boolean(value.collectOnStart))
      setSettingsError('')
    } catch (error) {
      setSettingsError(errorText(error))
    } finally {
      setSettingsLoading(false)
    }
  }, [])

  useEffect(() => {
    document.documentElement.dataset.theme = theme
    localStorage.setItem('price-watcher-theme', theme)
  }, [theme])

  useEffect(() => {
    loadProducts()
    loadStatus()
    const timer = setInterval(loadStatus, 30000)
    return () => clearInterval(timer)
  }, [loadProducts, loadStatus])

  useEffect(() => {
    if (tab === 'activity') loadActivity()
    if (tab === 'settings') loadSettings()
  }, [tab, loadActivity, loadSettings])

  useEffect(() => {
    if (selectedId) {
      loadDetail(selectedId)
    } else {
      setDetailProduct(null)
      setDetailSamples([])
      setDetailError('')
    }
  }, [selectedId, loadDetail])

  useEffect(() => {
    if (!addOpen) return undefined
    const timer = setTimeout(() => addInputRef.current?.focus(), 0)
    const onKeyDown = (event) => {
      if (event.key === 'Escape' && !addLoading) setAddOpen(false)
    }
    window.addEventListener('keydown', onKeyDown)
    return () => {
      clearTimeout(timer)
      window.removeEventListener('keydown', onKeyDown)
    }
  }, [addOpen, addLoading])

  useEffect(() => {
    const off = EventsOn('collect', () => {
      loadStatus()
      loadProducts(true)
      const id = selectedRef.current
      if (id) loadDetail(id, true)
      if (tabRef.current === 'activity') loadActivity()
    })
    return () => {
      if (typeof off === 'function') off()
    }
  }, [loadActivity, loadDetail, loadProducts, loadStatus])

  const openProduct = useCallback(
    (id) => {
      navigate({ tab: 'products', selectedId: id })
    },
    [navigate],
  )

  const goToNav = (id) => {
    navigate({ tab: id, selectedId: null })
  }

  const handleAdd = async (event) => {
    event.preventDefault()
    const url = addUrl.trim()
    if (!url) {
      setAddError('Вставь ссылку на карточку Ozon или Wildberries.')
      return
    }
    setAddLoading(true)
    setAddError('')
    try {
      const product = await api.addProduct(url)
      setAddLoading(false)
      setAddOpen(false)
      setAddUrl('')
      await loadProducts(true)
      openProduct(product.id)
      await loadStatus()
    } catch (error) {
      setAddError(errorText(error))
      setAddLoading(false)
    }
  }

  const handleCollectAll = async () => {
    setGlobalError('')
    try {
      await api.collectAll()
      setStatus((previous) => ({ ...(previous || {}), collecting: true }))
      loadStatus()
    } catch (error) {
      setGlobalError(errorText(error))
    }
  }

  const handleCollectProduct = async (id) => {
    setDetailBusy('collect')
    setDetailError('')
    try {
      const product = await api.collectProduct(id)
      setDetailProduct(product)
      const samples = await api.getSamples(id, 'all')
      setDetailSamples(samples || [])
      await loadProducts(true)
      await loadStatus()
    } catch (error) {
      setDetailError(errorText(error))
    } finally {
      setDetailBusy('')
    }
  }

  const handleRecordPrice = async (event) => {
    event.preventDefault()
    if (!selectedId) return
    setDetailBusy('record')
    setManualError('')
    try {
      await api.recordPrice(selectedId, manualPrice.trim())
      setManualPrice('')
      const [product, samples] = await Promise.all([api.getProduct(selectedId), api.getSamples(selectedId, 'all')])
      setDetailProduct(product)
      setDetailSamples(samples || [])
      await loadProducts(true)
    } catch (error) {
      setManualError(errorText(error))
    } finally {
      setDetailBusy('')
    }
  }

  const handleRemove = async (id) => {
    if (!window.confirm('Снять товар с отслеживания? История замеров сохранится.')) return
    try {
      await api.removeProduct(id)
      await loadProducts(true)
      if (selectedId === id) {
        navigate({ tab: 'products', selectedId: null }, true)
      }
    } catch (error) {
      setProductsError(errorText(error))
    }
  }

  const handleSaveSettings = async (event) => {
    event.preventDefault()
    setSettingsSaved('')
    setSettingsError('')
    const minutes = Number(intervalMinutes)
    if (!Number.isInteger(minutes) || minutes < 1) {
      setSettingsError('Интервал должен быть целым числом минут, не меньше 1.')
      return
    }
    const delay = Number(requestDelaySeconds)
    if (!Number.isInteger(delay) || delay < 1 || delay > 300) {
      setSettingsError('Пауза между товарами должна быть целым числом от 1 до 300 секунд.')
      return
    }
    try {
      await api.saveSettings({ intervalMinutes: minutes, collectOnStart, requestDelaySeconds: delay })
      setSettingsSaved('Настройки сохранены.')
      await loadStatus()
      await loadSettings()
    } catch (error) {
      setSettingsError(errorText(error))
    }
  }

  const handleImportCookies = async (event) => {
    event.preventDefault()
    setCookieMessage('')
    setCookieError('')
    const path = cookiePath.trim()
    if (!path) {
      setCookieError('Укажи путь к Netscape cookie-файлу.')
      return
    }
    try {
      await api.importCookies(path)
      setCookieMessage('Cookies импортированы. Следующие замеры будут использовать эту сессию.')
      setCookiePath('')
    } catch (error) {
      setCookieError(errorText(error))
    }
  }

  const collecting = Boolean(status?.collecting)
  const activeProduct = detailProduct
  const journal = useMemo(() => [...detailSamples].reverse().slice(0, 40), [detailSamples])

  return (
    <div className="app">
      <aside className="sidebar">
        <div className="brand">
          <span className="brand-mark" aria-hidden="true" />
          <span>Price Watcher</span>
        </div>
        <nav className="nav" aria-label="Основная навигация">
          {NAV.map((item) => (
            <button
              key={item.id}
              type="button"
              className={`nav-item ${tab === item.id ? 'active' : ''}`}
              aria-current={tab === item.id ? 'page' : undefined}
              onClick={() => goToNav(item.id)}
            >
              {item.label}
            </button>
          ))}
        </nav>
        <div className="sidebar-status">
          {collecting ? (
            <span className="status-dot collecting" aria-hidden="true" />
          ) : (
            <span className="status-dot" aria-hidden="true" />
          )}
          <div>
            <div className="status-title">{collecting ? 'Идёт сбор…' : 'Сбор не идёт'}</div>
            {status?.lastRun && <div className="muted small">Последний: {formatDate(status.lastRun)}</div>}
            {status?.nextRun && !collecting && (
              <div className="muted small">Следующий: {formatDate(status.nextRun)}</div>
            )}
          </div>
        </div>
      </aside>

      <main className="main">
        {tab === 'products' && !selectedId && (
          <section>
            <div className="page-header">
              <h1>Товары</h1>
              <div className="header-actions">
                <button type="button" className="btn btn-primary" onClick={() => setAddOpen(true)}>
                  Добавить товар
                </button>
                <button
                  type="button"
                  className="btn"
                  onClick={handleCollectAll}
                  disabled={collecting || products.length === 0}
                >
                  {collecting ? 'Идёт сбор…' : 'Проверить все'}
                </button>
              </div>
            </div>
            <ErrorBlock message={globalError} />
            <ErrorBlock message={productsError} onRetry={() => loadProducts()} />
            {productsLoading ? (
              <LoadingBlock text="Загружаем товары…" />
            ) : products.length === 0 ? (
              <div className="empty-state">
                <h2>Пока нет товаров</h2>
                <p>
                  Добавь ссылку на карточку Ozon или Wildberries — приложение будет периодически проверять обычную цену
                  без скидок за карту и хранить историю замеров.
                </p>
                <button type="button" className="btn btn-primary" onClick={() => setAddOpen(true)}>
                  Добавить товар
                </button>
              </div>
            ) : (
              <ul className="product-list">
                {products.map((product) => (
                  <li key={product.id} className="product-row">
                    <button
                      type="button"
                      className="product-open"
                      onClick={() => openProduct(product.id)}
                      aria-label={`Открыть карточку: ${product.name || product.id}`}
                    >
                      <ProductImage id={product.id} imageUrl={product.imageUrl} alt={product.name} />
                      <div className="product-main">
                        <div className="product-name">{product.name || 'Название ещё не получено'}</div>
                        <div className="product-meta">
                          <span className="market">{marketplaceLabel(product.marketplace, product.id)}</span>
                          <span className={isErrorStatus(product.lastStatus) ? 'status-error' : 'muted'}>
                            {statusLabel(product.lastStatus)}
                          </span>
                        </div>
                      </div>
                      <div className="product-metrics">
                        <div>
                          <span className="metric-label">Сейчас</span>
                          <span className="metric-value">
                            {product.current ? formatPrice(product.current.cents) : '—'}
                          </span>
                        </div>
                        <div>
                          <span className="metric-label">Минимум</span>
                          <span className="metric-value">
                            {product.minimum ? formatPrice(product.minimum.cents) : '—'}
                          </span>
                        </div>
                        <div>
                          <span className="metric-label">Изменение</span>
                          <span className="metric-value">
                            <ChangeValue current={product.current} previous={product.previous} />
                          </span>
                        </div>
                        <div>
                          <span className="metric-label">Проверен</span>
                          <span className="metric-value">{formatDate(product.lastChecked)}</span>
                        </div>
                      </div>
                    </button>
                    <details className="row-menu">
                      <summary aria-label={`Действия для ${product.name || product.id}`}>⋯</summary>
                      <div className="menu-panel">
                        <button type="button" onClick={() => openProduct(product.id)}>
                          Открыть карточку
                        </button>
                        <button
                          type="button"
                          disabled={collecting}
                          onClick={(event) => {
                            event.currentTarget.closest('details')?.removeAttribute('open')
                            openProduct(product.id)
                            handleCollectProduct(product.id)
                          }}
                        >
                          Проверить сейчас
                        </button>
                        <button
                          type="button"
                          className="danger"
                          onClick={(event) => {
                            event.currentTarget.closest('details')?.removeAttribute('open')
                            handleRemove(product.id)
                          }}
                        >
                          Снять с отслеживания
                        </button>
                      </div>
                    </details>
                  </li>
                ))}
              </ul>
            )}
          </section>
        )}

        {tab === 'products' && selectedId && (
          <section>
            <button type="button" className="back-link" onClick={() => navigate({ tab: 'products', selectedId: null })}>
              ← Все товары
            </button>
            <ErrorBlock message={detailError} onRetry={() => loadDetail(selectedId)} />
            {detailLoading ? (
              <LoadingBlock text="Загружаем карточку товара…" />
            ) : activeProduct ? (
              <>
                <div className="detail-head">
                  <ProductImage id={activeProduct.id} imageUrl={activeProduct.imageUrl} alt={activeProduct.name} size="lg" />
                  <div className="detail-title">
                    <h1>{activeProduct.name || 'Название ещё не получено'}</h1>
                    <div className="detail-sub">
                      <span className="market">{marketplaceLabel(activeProduct.marketplace, activeProduct.id)}</span>
                      <a
                        href={activeProduct.url}
                        onClick={(event) => {
                          event.preventDefault()
                          BrowserOpenURL(activeProduct.url)
                        }}
                      >
                        Открыть на сайте
                      </a>
                    </div>
                  </div>
                </div>
                {activeProduct.removed && (
                  <div className="notice">Товар снят с отслеживания. История замеров сохранена.</div>
                )}
                <div className="stats-row">
                  <div className="stat">
                    <div className="metric-label">Текущая цена</div>
                    <div className="stat-value">{activeProduct.current ? formatPrice(activeProduct.current.cents) : '—'}</div>
                    {activeProduct.current && <div className="muted small">{formatDate(activeProduct.current.time)}</div>}
                  </div>
                  <div className="stat">
                    <div className="metric-label">Минимум</div>
                    <div className="stat-value">{activeProduct.minimum ? formatPrice(activeProduct.minimum.cents) : '—'}</div>
                    {activeProduct.minimum && <div className="muted small">{formatDate(activeProduct.minimum.time)}</div>}
                  </div>
                  <div className="stat">
                    <div className="metric-label">Изменение</div>
                    <div className="stat-value">
                      <ChangeValue current={activeProduct.current} previous={activeProduct.previous} />
                    </div>
                    {activeProduct.previous && (
                      <div className="muted small">Предыдущая: {formatPrice(activeProduct.previous.cents)}</div>
                    )}
                  </div>
                  <div className="stat">
                    <div className="metric-label">Последняя проверка</div>
                    <div className="stat-value stat-value-small">{formatDate(activeProduct.lastChecked)}</div>
                    <div className={isErrorStatus(activeProduct.lastStatus) ? 'status-error small' : 'muted small'}>
                      {statusLabel(activeProduct.lastStatus)}
                    </div>
                    {activeProduct.lastDetail && (
                      <div className="diagnostic-detail">{activeProduct.lastDetail}</div>
                    )}
                  </div>
                </div>
                <div className="action-bar">
                  <button
                    type="button"
                    className="btn btn-primary"
                    disabled={detailBusy !== '' || collecting || activeProduct.removed}
                    onClick={() => handleCollectProduct(activeProduct.id)}
                  >
                    {detailBusy === 'collect' ? 'Проверяем…' : 'Проверить сейчас'}
                  </button>
                  <button
                    type="button"
                    className="btn btn-danger-outline"
                    disabled={detailBusy !== '' || activeProduct.removed}
                    onClick={() => handleRemove(activeProduct.id)}
                  >
                    Снять с отслеживания
                  </button>
                </div>
                <div className="panel">
                  <h2>История цены</h2>
                  <PriceChart samples={detailSamples} />
                </div>
                <div className="panel">
                  <h2>Ручная запись цены</h2>
                  <form className="inline-form" onSubmit={handleRecordPrice}>
                    <label className="sr-only" htmlFor="manual-price">
                      Обычная цена в рублях
                    </label>
                    <input
                      id="manual-price"
                      type="text"
                      inputMode="decimal"
                      placeholder="Например, 599,90"
                      value={manualPrice}
                      onChange={(event) => setManualPrice(event.target.value)}
                      disabled={detailBusy !== '' || activeProduct.removed}
                    />
                    <button
                      type="submit"
                      className="btn"
                      disabled={detailBusy !== '' || manualPrice.trim() === '' || activeProduct.removed}
                    >
                      {detailBusy === 'record' ? 'Сохраняем…' : 'Записать цену'}
                    </button>
                  </form>
                  {manualError && <div className="error-inline" role="alert">{manualError}</div>}
                </div>
                <div className="panel">
                  <h2>Журнал попыток</h2>
                  {journal.length === 0 ? (
                    <div className="empty-inline">Попыток замера пока нет.</div>
                  ) : (
                    <div className="journal">
                      {journal.map((sample, index) => (
                        <div className="journal-row" key={`${sample.time}-${index}`}>
                          <span className="journal-time">{formatDate(sample.time)}</span>
                          <span className={sample.price !== null ? 'journal-price' : 'journal-status'}>
                            {sample.price !== null ? formatPrice(sample.price) : '—'}
                          </span>
                          <div className="journal-result">
                            <span className={isErrorStatus(sample.status) ? 'status-error' : 'muted'}>
                              {statusLabel(sample.status)}
                            </span>
                            {sample.detail && <span className="diagnostic-detail">{sample.detail}</span>}
                          </div>
                        </div>
                      ))}
                    </div>
                  )}
                </div>
              </>
            ) : null}
          </section>
        )}

        {tab === 'activity' && (
          <section>
            <div className="page-header">
              <h1>История и активность</h1>
              <button type="button" className="btn" onClick={loadActivity} disabled={activityLoading}>
                Обновить
              </button>
            </div>
            <ErrorBlock message={activityError} onRetry={loadActivity} />
            {activityLoading ? (
              <LoadingBlock text="Загружаем события…" />
            ) : activity.length === 0 ? (
              <div className="empty-state">
                <h2>Событий пока нет</h2>
                <p>Здесь появятся последние попытки замера цен.</p>
              </div>
            ) : (
              <div className="activity-list">
                {activity.map((event, index) => {
                  const failed = isErrorStatus(event.status)
                  return (
                    <div className="activity-row" key={`${event.productId}-${event.time}-${index}`}>
                      <span className="journal-time">{formatDate(event.time)}</span>
                      <div className="activity-product">
                        <button type="button" className="link-button" onClick={() => openProduct(event.productId)}>
                          {event.name || event.productId}
                        </button>
                        <span className="market">{marketplaceLabel(event.marketplace, event.productId)}</span>
                      </div>
                      <div className="activity-result">
                        {failed ? (
                          <span className="status-error">{event.status}</span>
                        ) : (
                          <span>{statusLabel(event.status)}</span>
                        )}
                        {event.detail && <span className="diagnostic-detail">{event.detail}</span>}
                        {event.price !== null && <span className="journal-price">{formatPrice(event.price)}</span>}
                      </div>
                    </div>
                  )
                })}
              </div>
            )}
          </section>
        )}

        {tab === 'settings' && (
          <section>
            <div className="page-header">
              <h1>Настройки</h1>
            </div>
            <ErrorBlock message={settingsError} onRetry={loadSettings} />
            {settingsLoading && !settings ? (
              <LoadingBlock text="Загружаем настройки…" />
            ) : (
              <>
                <form className="panel form-panel" onSubmit={handleSaveSettings}>
                  <h2>Расписание сбора</h2>
                  <label className="field">
                    <span>Интервал сбора, минут</span>
                    <input
                      type="number"
                      min="1"
                      max="10080"
                      step="1"
                      value={intervalMinutes}
                      onChange={(event) => setIntervalMinutes(event.target.value)}
                    />
                  </label>
                  <label className="field">
                    <span>Пауза между товарами, секунд</span>
                    <input
                      type="number"
                      min="1"
                      max="300"
                      step="1"
                      value={requestDelaySeconds}
                      onChange={(event) => setRequestDelaySeconds(event.target.value)}
                    />
                    <span className="muted small">Перед первым запросом паузы нет; сбор всегда идёт последовательно.</span>
                  </label>
                  <label className="checkbox-field">
                    <input
                      type="checkbox"
                      checked={collectOnStart}
                      onChange={(event) => setCollectOnStart(event.target.checked)}
                    />
                    <span>Запускать сбор при старте приложения</span>
                  </label>
                  <div className="form-actions">
                    <button type="submit" className="btn btn-primary">
                      Сохранить
                    </button>
                    {settingsSaved && <span className="success-text">{settingsSaved}</span>}
                  </div>
                </form>

                <div className="panel form-panel">
                  <h2>Оформление</h2>
                  <label className="checkbox-field">
                    <input
                      type="checkbox"
                      checked={theme === 'dark'}
                      onChange={(event) => setTheme(event.target.checked ? 'dark' : 'light')}
                    />
                    <span>Тёмная тема</span>
                  </label>
                </div>

                <form className="panel form-panel" onSubmit={handleImportCookies}>
                  <h2>Cookies</h2>
                  <p className="muted">
                    Импортируй собственный экспорт cookies в Netscape-формате. Он заменит текущую сессию Moli.
                  </p>
                  <label className="field">
                    <span>Путь к cookie-файлу</span>
                    <input
                      type="text"
                      placeholder="/home/user/Downloads/market-cookies.txt"
                      value={cookiePath}
                      onChange={(event) => setCookiePath(event.target.value)}
                    />
                  </label>
                  <div className="form-actions">
                    <button type="submit" className="btn">
                      Импортировать cookies
                    </button>
                  </div>
                  {cookieMessage && <div className="success-text">{cookieMessage}</div>}
                  {cookieError && <div className="error-inline" role="alert">{cookieError}</div>}
                </form>

                <div className="panel">
                  <h2>Данные приложения</h2>
                  <div className="path-row">
                    <span className="metric-label">База данных</span>
                    <code>{settings?.dbPath || '—'}</code>
                  </div>
                  <div className="path-row">
                    <span className="metric-label">Профиль Moli и cookies</span>
                    <code>{settings?.dataDir || '—'}</code>
                  </div>
                </div>
              </>
            )}
          </section>
        )}
      </main>

      {addOpen && (
        <div className="modal-backdrop" role="presentation" onMouseDown={(event) => {
          if (event.target === event.currentTarget && !addLoading) setAddOpen(false)
        }}>
          <div className="modal" role="dialog" aria-modal="true" aria-labelledby="add-title">
            <h2 id="add-title">Добавить товар</h2>
            <p className="muted">Вставь HTTPS-ссылку на карточку Ozon или Wildberries. Короткая ссылка Ozon тоже подойдёт.</p>
            <form onSubmit={handleAdd}>
              <label className="field">
                <span>Ссылка на товар</span>
                <input
                  ref={addInputRef}
                  type="url"
                  placeholder="https://www.ozon.ru/product/..."
                  value={addUrl}
                  onChange={(event) => setAddUrl(event.target.value)}
                  disabled={addLoading}
                  aria-invalid={addError ? 'true' : undefined}
                />
              </label>
              {addError && <div className="error-inline" role="alert">{addError}</div>}
              <div className="modal-actions">
                <button type="button" className="btn" onClick={() => setAddOpen(false)} disabled={addLoading}>
                  Отмена
                </button>
                <button type="submit" className="btn btn-primary" disabled={addLoading}>
                  {addLoading ? 'Добавляем…' : 'Добавить'}
                </button>
              </div>
            </form>
          </div>
        </div>
      )}
    </div>
  )
}

export default App
