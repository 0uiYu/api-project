import { Link } from '@tanstack/react-router'
import {
  Fragment,
  isValidElement,
  useEffect,
  useRef,
  useState,
  type CSSProperties,
  type ReactNode,
} from 'react'
import { useTranslation } from 'react-i18next'

import { formatNumber as num } from '@/lib/format'

import { HeadlineNumber, Spark, Trend } from './operations-charts'
import {
  useOperations,
  type Report,
  type Growth,
  type Live,
  type Funding,
  type Period,
  dayKey,
  values,
  costs,
  money,
  purchased,
  percent,
  margin,
} from './operations-data'
import { inks } from './operations-palette'

import './operations.css'

function Delta({
  current,
  previous,
  label,
  inverse = false,
}: {
  current?: number | null
  previous?: number | null
  label: string
  inverse?: boolean
}) {
  const change =
    current != null && previous != null && previous !== 0
      ? (current - previous) / Math.abs(previous)
      : null
  let tone = 'muted',
    sign = ''
  if (change != null) {
    tone = change * (inverse ? -1 : 1) < 0 ? 'red' : 'green'
    if (change > 0) {
      sign = '↑ '
    }
    if (change < 0) {
      sign = '↓ '
    }
  }
  return (
    <span className='delta'>
      <small>{label}</small>
      <b className={tone}>
        {change == null ? '—' : sign + percent(Math.abs(change))}
      </b>
    </span>
  )
}
function Table({
  headers,
  sortedColumn,
  ascending,
  rows,
  empty,
}: {
  headers: string[]
  sortedColumn?: number
  ascending?: boolean
  rows: ReactNode[][]
  empty: string
}) {
  const direction = ascending ? 'ascending' : 'descending'
  return (
    <table>
      <thead>
        <tr>
          {headers.map((h, column) => (
            <th key={h} aria-sort={column === sortedColumn ? direction : undefined}>
              {h}{column === sortedColumn && (ascending ? ' ↑' : ' ↓')}
            </th>
          ))}
        </tr>
      </thead>
      <tbody>
        {rows.length ? (
          rows.map((row) => (
            <tr key={isValidElement(row[0]) ? row[0].key : String(row[0])}>
              {row.map((v, j) => (
                <td className={j === sortedColumn ? 'sorted-value' : undefined} key={headers[j]}>{v}</td>
              ))}
            </tr>
          ))
        ) : (
          <tr>
            <td colSpan={headers.length}>{empty}</td>
          </tr>
        )}
      </tbody>
    </table>
  )
}
function Bar({
  name,
  value,
  max = 100,
  description,
  index,
}: {
  name: string
  value?: number
  max?: number
  description?: string
  index: number
}) {
  return (
    <div className='rank'>
      <div className='row'>
        {name}
        <b>{description ?? (value == null ? '—' : percent(value / 100))}</b>
      </div>
      <div className='track'>
        <div
          style={{
            width: `${Math.min(100, ((value || 0) * 100) / (max || 1))}%`,
            background: inks[index],
          }}
        />
      </div>
    </div>
  )
}
function DashboardClock({ onDay }: { onDay: (day: string) => void }) {
  const [stamp, setStamp] = useState(Date.now)
  useEffect(() => {
    const timer = setInterval(() => {
      setStamp(Date.now())
      onDay(dayKey())
    }, 1000)
    return () => clearInterval(timer)
  }, [onDay])
  return <time>{new Date(stamp + 28800000).toISOString().slice(11, 19)}</time>
}
export function AdminOverviewDashboard() {
  const { i18n, t } = useTranslation()
  const zh = i18n.language.startsWith('zh')
  const l = (cn: string, en: string) => (zh ? cn : en)
  const root = useRef<HTMLDivElement>(null)
  const viewport = useRef<HTMLDivElement>(null)
  const dialog = useRef<HTMLDialogElement>(null)
  const [theme, setTheme] = useState(() =>
    localStorage.getItem('operations-theme') === 'indigo' ? 'indigo' : 'mist'
  )
  const [today, setToday] = useState(() => dayKey())
  const [wall, setWall] = useState(false)
  const [period, setPeriod] = useState(0)
  const [custom, setCustom] = useState<Period>({ from: dayKey(-6), to: today })
  const [speed, setSpeed] = useState(5)
  const [sort, setSort] = useState(0)
  const [ascending, setAscending] = useState(false)
  const [activeSection, setActiveSection] = useState('cards')
  const [tour, setTour] = useState(false)
  const [showTop, setShowTop] = useState(false)
  const goToTop = () => {
    setTour(false)
    setActiveSection('cards')
    viewport.current?.scrollTo({
      top: 0,
      behavior: window.matchMedia('(prefers-reduced-motion: reduce)').matches
        ? 'auto'
        : 'smooth',
    })
  }
  const [refreshing, setRefreshing] = useState(false)
  const [refreshStatus, setRefreshStatus] = useState('')
  const [attention, setAttention] = useState(false)
  const [detail, setDetail] = useState('')
  const [dateError, setDateError] = useState(false)
  const bounds =
    period === 4
      ? custom
      : {
          from: dayKey([0, -1, -6, -29][period]),
          to: period === 1 ? dayKey(-1) : today,
        }
  const report = useOperations<Report>('operations', 60000, bounds)
  const growth = useOperations<Growth>('user-growth', 60000)
  const funding = useOperations<Funding>('funding', 60000)
  const live = useOperations<Live>('realtime', speed * 1000)
  const queries = [report, growth, funding, live]
  const refresh = async () => {
    if (refreshing) return
    setRefreshing(true)
    setRefreshStatus('')
    try {
      const results = await Promise.all(queries.map(q => q.refreshNow()))
      const failed = results.filter(q => !q.isSuccess).length
      const time = new Date(Date.now() + 28800000).toISOString().slice(11, 19)
      setRefreshStatus(failed
        ? l(`${failed} 项刷新失败`, `${failed} failed`)
        : l('已刷新 ', 'Updated ') + time)
    } catch {
      setRefreshStatus(l('刷新失败，请重试', 'Refresh failed. Retry'))
    } finally {
      setRefreshing(false)
    }
  }
  const r = report.data,
    g = growth.data,
    f = funding.data,
    v = live.data
  const reference = !purchased(r?.Current)
  const costLabel = reference
    ? l('参考成本', 'Reference cost')
    : l('采购成本', 'Purchase cost')
  const profitLabel = reference
    ? l('参考毛利润', 'Reference profit')
    : l('毛利润', 'Gross profit')
  const labels = [
    profitLabel,
    l('充值到账额度', 'Top-up credits'),
    l('用户消费', 'Usage'),
    costLabel,
    r?.ErrorsEnabled
      ? l('请求日志数', 'Request logs')
      : l('消费记录数', 'Usage records'),
  ]
  const periods = [
    l('今日', 'Today'),
    l('昨日', 'Yesterday'),
    l('近 7 天', '7 days'),
    l('近 30 天', '30 days'),
    l('自定义', 'Custom'),
  ]
  const empty = l('暂无数据', 'No data')
  const compare = l('较昨日同期', 'vs yesterday')
  const totals = r ? values(r.Current, r.Unit, reference, r.ErrorsEnabled) : []
  const previous = r
    ? values(r.Previous, r.Unit, reference, r.ErrorsEnabled)
    : []
  const trend =
    r?.Trend.map((p) => values(p, r.Unit, reference, r.ErrorsEnabled)) ?? []
  const shares = r ? margin(r.Current, r.Unit, reference) : null
  const current = r?.Current
  const extra = [
    l('毛利率 ', 'Margin ') + percent(shares),
    l('成功订单 ', 'Orders ') +
      (r ? num(r.Payments?.reduce((s, p) => s + p.Orders, 0) ?? 0) : '—'),
    l('退款记录 ', 'Refund records ') + num(current?.Refunds),
    l('成本覆盖率 ', 'Cost coverage ') +
      percent(
        current?.Calls
          ? (reference ? current.Known : current.Purchased) / current.Calls
          : null
      ),
    r?.ErrorsEnabled
      ? l('错误记录 ', 'Errors ') + num(current?.Failures)
      : l('未启用错误日志', 'Error logging off'),
  ]
  const title = l('智能运营中心', 'Operations Center')
  const open = (key: string) => {
    setDetail(key)
    setDateError(false)
    dialog.current?.showModal()
  }
  useEffect(() => {
    const sync = () => {
      const fullscreen = document.fullscreenElement === root.current
      setWall(fullscreen)
      setTour(false)
      if (fullscreen) {
        viewport.current?.scrollTo({ top: 0 })
        setActiveSection('cards')
      }
    }
    document.addEventListener('fullscreenchange', sync)
    return () => document.removeEventListener('fullscreenchange', sync)
  }, [])
  useEffect(() => {
    const board = viewport.current
    if (!board) return
    const update = () => {
      setShowTop(board.scrollTop > 160)
      if (board.scrollTop <= 1) setActiveSection('cards')
    }
    update()
    board.addEventListener('scroll', update, { passive: true })
    return () => board.removeEventListener('scroll', update)
  }, [wall])

  useEffect(() => {
    const board = viewport.current
    const shell = root.current
    if (!wall || !tour || !board || !shell) return
    let holdUntil = 0
    const pause = (event: Event) => {
      if (event.target instanceof Element && event.target.closest('.tour')) return
      setTour(false)
    }
    const events = ['wheel', 'pointerdown', 'pointermove', 'touchstart', 'keydown']
    for (const name of events) {
      shell.addEventListener(name, pause, { passive: true, capture: true })
    }
    const timer = window.setInterval(() => {
      if (document.hidden || dialog.current?.open) return
      const end = board.scrollHeight - board.clientHeight
      if (end <= 0) return
      const now = performance.now()
      if (now < holdUntil) return
      if (board.scrollTop >= end - 1) {
        if (!holdUntil) {
          holdUntil = now + 2500
          return
        }
        board.scrollTop = 0
        setActiveSection('cards')
        holdUntil = now + 1800
      } else {
        holdUntil = 0
        board.scrollTop += 1
      }
    }, 40)
    return () => {
      window.clearInterval(timer)
      for (const name of events) {
        shell.removeEventListener(name, pause, true)
      }
    }
  }, [wall, tour])

  const logs = (model?: string, username?: string, channel?: number) => (
    <Link
      to='/usage-logs/$section'
      params={{ section: 'common' }}
      search={{
        model,
        username,
        channel: channel?.toString(),
        startTime: r && r.Start * 1000,
        endTime: r && (r.End - 1) * 1000,
      }}
    >
      {l('查看日志', 'Logs')} ↗
    </Link>
  )
  const models = (r?.Models ?? []).map((m) => {
    const cost = costs(m, reference),
      amount = m.Quota / (r?.Unit || 1)
    return {
      ...m,
      cost,
      amount,
      profit: cost == null ? null : amount - cost,
      rate: margin(m, r?.Unit || 1, reference),
    }
  })
  const metrics = [profitLabel, l('调用量', 'Calls'), l('毛利率', 'Margin')]
  const score = (m: (typeof models)[number]) => [m.profit, m.Calls, m.rate][sort]
  models.sort((a, b) => {
    const x = score(a), y = score(b)
    if (x == null && y == null) return a.Label.localeCompare(b.Label)
    if (x == null) return 1
    if (y == null) return -1
    return (ascending ? x - y : y - x) || a.Label.localeCompare(b.Label)
  })
  const sortedColumn = [4, 1, 5][sort]
  const modelTable = (
    <Table
      empty={empty}
      sortedColumn={sortedColumn}
      ascending={ascending}
      headers={[
        l('模型', 'Model'),
        l('调用', 'Calls'),
        l('消费', 'Usage'),
        costLabel,
        profitLabel,
        l('毛利率', 'Margin'),
      ]}
      rows={models.slice(0, detail === 'models' ? 100 : 6).map((m) => [
        <Link
          key={m.Label}
          to='/usage-logs/$section'
          params={{ section: 'common' }}
          search={{
            model: m.Label,
            startTime: r && r.Start * 1000,
            endTime: r && (r.End - 1) * 1000,
          }}
        >
          {m.Label || '—'}
        </Link>,
        num(m.Calls),
        money(m.amount),
        money(m.cost),
        <span
          key='profit'
          className={m.profit != null && m.profit < 0 ? 'red' : 'green'}
        >
          {money(m.profit)}
        </span>,
        percent(m.rate),
      ])}
    />
  )
  const channelLogs = new Map(r?.Channels?.map((c) => [c.Entity, c]))
  const channels = (f?.Channels ?? []).map((c) => {
    const logs = channelLogs.get(c.Id)
    const fresh =
      c.BalanceUpdatedTime > 0 &&
      (c.Manual || Date.now() / 1000 - c.BalanceUpdatedTime < 86400)
    let status: string | null = null
    if (c.Status !== 1) {
      status = l('已停用', 'Disabled')
    } else if (c.Risk) {
      const reasons = []
      if (c.Risk === 'paused') reasons.push(t('Paused'))
      if (c.Risk === 'low') reasons.push(t('Low balance'))
      if (c.Risk === 'cooling') reasons.push(c.RateLimited ? t('Upstream rate limit') : t('Repeated upstream failures'))
      if (c.SyncFailed || c.Risk === 'sync') reasons.push(t('Balance sync failed'))
      if (c.BelowCost || c.Risk === 'loss') reasons.push(t('Negative margin'))
      if (c.Pending) reasons.push(t('Pending purchase costs: {{count}}', { count: c.Pending }))
      status = reasons.join(' · ')
    } else if (!fresh) {
      status = l('余额待更新', 'Balance stale')
    } else if (c.Balance <= 0) {
      status = l('余额不足', 'Low balance')
    } else if (c.ResponseTime > 3000) {
      status = l('响应慢', 'Slow')
    }

    return { ...c, fresh, status, logs }
  })
  const enabled = channels.filter((c) => c.Status === 1)
  const balance =
    enabled.length && enabled.every((c) => c.fresh)
      ? enabled.reduce((a, c) => a + c.Balance, 0)
      : null
  const weekRef = !purchased(f?.Week)
  const week = f && f.Week.Calls ? costs(f.Week, weekRef) : null
  const liability = f ? f.Outstanding / f.Unit : null
  const expected =
    f && week != null && f.Week.Quota > 0
      ? (f.Outstanding * week) / f.Week.Quota
      : null
  const cover = balance != null && expected ? balance / expected : null
  const alerts: ReactNode[] = []
  if (f && !channels.some(c => c.Status === 1 && !['paused','cooling'].includes(c.Risk || ''))) {
    alerts.push(<span key="no-channel">{t('No available upstream channels')}</span>)
  }
  for (const m of models) {
    if (m.profit != null && m.profit < 0) {
      alerts.push(
        <Fragment key={`model-${m.Label}`}>
          {m.Label} · {profitLabel} {money(m.profit)} {logs(m.Label)}
        </Fragment>
      )
    }
  }
  for (const c of channels) {
    if (c.Status === 3 || (c.Status === 1 && c.status && (c.fresh||c.Risk))) {
      alerts.push(
        <Link key={c.Id} to='/channels' search={{ filter: c.Name }}>
          {c.Name} · {c.status} ↗
        </Link>
      )
    }
  }
  if (f?.Stuck) {
    alerts.push(
      <Link key='tasks' to='/usage-logs/$section' params={{ section: 'task' }}>
        {l('超时任务', 'Overdue tasks')} · {f.Stuck} ↗
      </Link>
    )
  }
  if (v && v.Calls >= 10 && v.Failures / v.Calls > 0.05) {
    alerts.push(
      <Fragment key='failures'>
        {l('近一分钟失败率', 'Failure rate')} {percent(v.Failures / v.Calls)}{' '}
        {logs()}
      </Fragment>
    )
  }
  const errorLabels = [
    l('经营数据', 'Operations'),
    l('用户增长', 'User growth'),
    l('资金与渠道', 'Channels'),
    l('实时监控', 'Live'),
  ]
  let connection = v?.Cluster
    ? l('集群', 'Cluster')
    : l('当前节点', 'Local node')
  if (live.isError) {
    connection = l('连接异常', 'Offline')
  }
  if (!speed) {
    connection = l('已暂停', 'Paused')
  }
  let runway = l('缺少成本数据', 'Missing cost data')
  if (balance == null) {
    runway = l('余额数据不完整', 'Incomplete balances')
  } else if (week) {
    runway =
      l('预计可用 ', 'Runway ') + num((balance * 7) / week) + l(' 天', ' days')
  }
  const headline = (
    <div className='headline'>
      <h1>
        <span>
          <b>Stable API</b> · {title}
        </span>
      </h1>
      {zh && <p>INTELLIGENT OPERATIONS CENTER</p>}
    </div>
  )
  return (
    <div
      className={`ops-board${wall ? ' wall' : ''}`}
      ref={root}
      data-theme={theme}
    >
      <aside>
        <header>
          <div className='logo flex'>
            <svg viewBox='0 0 36 36' fill='#54e4b5'>
              <path d='M1 26 14 3h9L10 26zM13 33 26 10l5 8-9 15zM25 33l6-11 5 11z' />
            </svg>
            Stable API
          </div>
          <nav aria-label={l('运营中心导航', 'Dashboard navigation')}>
            {['cards', 'models', 'channels', 'alerts'].map((id, i) => (
              <button
                type='button'
                key={id}
                aria-current={activeSection === id ? 'location' : undefined}
                onClick={() => {
                  setTour(false)
                  if (id === 'cards') {
                    goToTop()
                    return
                  }
                  const board = viewport.current
                  const target = board?.querySelector('#' + id)
                  if (!board || !target) return
                  setActiveSection(id)
                  // Only move the dashboard viewport, never the admin layout.
                  const offset = target.getBoundingClientRect().top - board.getBoundingClientRect().top
                  board.scrollTo({
                    top: Math.max(0, board.scrollTop + offset - 16),
                    behavior: window.matchMedia('(prefers-reduced-motion: reduce)').matches
                      ? 'auto'
                      : 'smooth',
                  })
                }}
              >
                {
                  [
                    l('经营总览', 'Overview'),
                    l('模型与客户', 'Models'),
                    l('渠道监控', 'Channels'),
                    l('告警中心', 'Alerts'),
                  ][i]
                }
              </button>
            ))}
          </nav>
          <span className='live'>{connection}</span>
          <DashboardClock onDay={setToday} />
          <select className='ops-select'
            id='theme'
            aria-label={l('主题', 'Theme')}
            value={theme}
            onChange={(e) => {
              setTheme(e.target.value)
              localStorage.setItem('operations-theme', e.target.value)
            }}
          >
            <option value='mist'>{l('云雾白', 'Mist white')}</option>
            <option value='indigo'>{l('暮光蓝紫', 'Twilight')}</option>
          </select>
          {wall && (
            <button
              type='button'
              className='tour'
              aria-pressed={tour}
              onClick={() => setTour(!tour)}
            >
              {tour ? l('暂停巡览', 'Pause tour') : l('自动巡览', 'Auto tour')}
            </button>
          )}
          <button
            type='button'
            className='primary'
            onClick={async () => {
              try {
                if (wall) await document.exitFullscreen()
                else await root.current?.requestFullscreen()
              } catch {
                open('fullscreen')
              }
            }}
          >
            ⛶　{wall ? l('退出大屏', 'Exit') : l('全屏大屏', 'Fullscreen')}
          </button>
        </header>
      </aside>
      <div className='ops-viewport' ref={viewport} role='region' aria-label={title} tabIndex={0}>
      <main>
        <div className='row title'>
          <small id='date'>{today} · UTC+8</small>
          {headline}
          <div className='flex'>
            <div className='tabs' id='ranges'>
              {periods.map((s, i) => (
                <button
                  type='button'
                  key={s}
                  className={period === i ? 'on' : ''}
                  onClick={() => (i === 4 ? open('dates') : setPeriod(i))}
                >
                  {s}
                </button>
              ))}
            </div>
            <div className='refresh-control'>
              <button type='button' onClick={refresh} disabled={refreshing} aria-busy={refreshing}>
                <span aria-hidden='true'>↻</span> {refreshing ? l('刷新中…', 'Refreshing…') : l('刷新', 'Refresh')}
              </button>
              <small role='status'>{refreshStatus}</small>
            </div>
          </div>
        </div>
        {queries.map((q, i) =>
          q.isError ? (
            <div key={errorLabels[i]} className='ops-error red'>
              {errorLabels[i]} · {l('加载失败', 'Unavailable')}{' '}
              {q.dataUpdatedAt
                ? l('上次更新 ', 'Last updated ') +
                  new Date(q.dataUpdatedAt).toLocaleString(
                    zh ? 'zh-CN' : 'en-US'
                  )
                : ''}
            </div>
          ) : null
        )}
        <section className='kpis grid' id='cards'>
          {labels.map((name, i) => {
            const value = totals[i]
            const profitTone = value != null && value < 0 ? 'red' : 'green'
            const placeholder = report.isPending ? '…' : '—'
            const formatted = i === 4 ? num(value ?? 0, 'en-US') : money(value)
            return (
              <article
                key={name}
                tabIndex={0}
                role='button'
                onClick={() => open(String(i))}
                onKeyDown={(e) => {
                  if (e.key === 'Enter' || e.key === ' ') {
                    e.preventDefault()
                    open(String(i))
                  }
                }}
              >
                <label>
                  {period !== 4 && periods[period]}
                  {zh ? '' : ' '}
                  {name}
                </label>
                <strong key={value} className={i === 0 ? profitTone : ''}>
                  <HeadlineNumber
                    profit={i === 0 && Number(value) >= 0}
                    value={value == null ? placeholder : formatted}
                  />
                </strong>
                <Delta
                  current={value}
                  previous={previous[i]}
                  label={period === 0 ? compare : l('较上期', 'vs prior')}
                  inverse={i === 3}
                />
                <small>{extra[i]}</small>
                <Spark data={trend.map((p) => p[i])} color={inks[i]} />
              </article>
            )
          })}
        </section>
        <article className='growth'>
          {(['NewUsers', 'Active', 'First', 'Repeat'] as const).map((k, i) => (
            <div key={k}>
              {
                [
                  l('今日新增用户', 'New today'),
                  l('今日活跃用户', 'Active today'),
                  l('今日首次充值用户', 'First payers'),
                  l('今日复充用户', 'Repeat payers'),
                ][i]
              }
              <strong className={i === 0 ? 'blue' : undefined}>
                {num(g?.Today[k])}
              </strong>
              <Delta
                current={g?.Today[k]}
                previous={g?.Yesterday[k]}
                label={compare}
              />
            </div>
          ))}
          <div>
            {l('累计注册用户', 'Users')}
            <strong>{num(g?.Total)}</strong>
            <small>{l('截至当前', 'To date')}</small>
          </div>
          <div>
            <i />
            {l('当前在线用户', 'Online')}
            <strong className='green'>{num(v?.Online)}</strong>
            <small>{l('近 5 分钟调用用户', 'Active in 5 min')}</small>
          </div>
        </article>

        <section className='grid'>
          <Trend report={r} labels={labels} reference={reference} zh={zh} />
          <article>
            <div className='row'>
              <h2>{l('资金覆盖情况', 'Funding coverage')}</h2>
              <button
                type='button'
                className='link'
                id='explain'
                onClick={() => open('fund')}
              >
                {l('计算方式', 'Method')} ↗
              </button>
            </div>
            <div className='fund flex'>
              <div
                className='ring'
                style={
                  {
                    '--coverage': `${Math.min(100, 100 * (cover ?? 0))}%`,
                  } as CSSProperties
                }
              >
                <div>
                  <b>{cover == null ? '—' : `${Math.round(cover * 100)}%`}</b>
                  <small>{l('成本覆盖率', 'Coverage')}</small>
                </div>
              </div>
              <div>
                <small>{l('预计资金缺口', 'Projected shortfall')}</small>
                <strong className='amber'>
                  {money(
                    balance == null || expected == null
                      ? null
                      : Math.max(0, expected - balance)
                  )}
                </strong>
                <span className='badge warn'>{runway}</span>
              </div>
            </div>
            {[
              [l('用户剩余额度', 'User credits'), money(liability)],
              [l('预计履约成本', 'Estimated cost'), money(expected)],
              [l('上游可用余额', 'Upstream balance'), money(balance)],
            ].map(([k, val]) => (
              <div key={k} className='entry row'>
                {k}
                <b>{val}</b>
              </div>
            ))}
            <div className='forecast'>
              <div className='row'>
                {l('未来 7 天预计成本', '7-day forecast')}
                <b>{money(week)}</b>
              </div>
              <small>
                {weekRef
                  ? l('参考价估算', 'Reference estimate')
                  : l('采购价估算', 'Purchase estimate')}{' '}
                · {l('需补充 ', 'Shortfall ')}
                {money(
                  week == null || balance == null
                    ? null
                    : Math.max(0, week - balance)
                )}
              </small>
            </div>
          </article>
          <article>
            <div className='row'>
              <h2>{l('实时请求', 'Live requests')}</h2>
              <select className='ops-select'
                id='speed'
                aria-label={l('刷新频率', 'Refresh interval')}
                value={speed}
                onChange={(e) => setSpeed(Number(e.target.value))}
              >
                {[5, 15, 30, 60, 0].map((n) => (
                  <option key={n} value={n}>
                    {n ? `${n} s` : l('暂停', 'Pause')}
                  </option>
                ))}
              </select>
            </div>
            <div className='stats'>
              {[l('并发请求', 'Concurrent'), 'RPM', l('首字延迟', 'TTFT')].map(
                (name, i) => (
                  <div key={name}>
                    <small>{name}</small>
                    <b className='num'>
                      {
                        [
                          num(v?.Concurrent),
                          num(v?.Calls),
                          v?.Streams
                            ? `${num(Math.round(v.Wait / v.Streams))} ms`
                            : '—',
                        ][i]
                      }
                    </b>
                  </div>
                )
              )}
            </div>
            <div id='traffic'>
              <Spark data={v?.History ?? []} color='var(--mint)' />
            </div>
            <div className='row'>
              <small>{l('近 5 分钟', 'Last 5m')}</small>
              <small>
                {l('输出 TPM ', 'Output TPM ')}
                {num(v?.Output)}
              </small>
              <small>
                {l('成功率 ', 'Success ')}
                {percent(v?.Calls ? 1 - v.Failures / v.Calls : null)}
              </small>
            </div>
          </article>
          <article id='users'>
            <div className='row'>
              <h2>{l('新用户转化', 'New user conversion')}</h2>
              <small>{l('近 7 天新用户', 'New in 7 days')}</small>
            </div>
            <div className='stats'>
              {[
                l('注册', 'Registered'),
                l('充值且调用人数', 'Paid & active users'),
                l('转化率', 'Conversion'),
              ].map((v, i) => (
                <div key={v}>
                  <small>{v}</small>
                  <b className='num'>
                    {
                      [
                        num(g?.Registered),
                        num(g?.Paid),
                        percent(g?.Registered ? g.Paid / g.Registered : null),
                      ][i]
                    }
                  </b>
                </div>
              ))}
            </div>
            {[g?.Registered, g?.Called, g?.Paid].map((v, i) => (
              <Bar
                key={['registered', 'called', 'paid'][i]}
                index={[2, 1, 0][i]}
                name={
                  [
                    l('注册用户', 'Registered'),
                    l('已调用', 'Called'),
                    l('充值且调用', 'Paid & active'),
                  ][i]
                }
                value={v}
                max={g?.Registered}
                description={num(v)}
              />
            ))}
            <p className='conversion-note'>
              {l('统计近 7 天注册的新用户。期间充值成功且有调用消费记录的用户，每人只算一次。转化率 = 这部分人数 ÷ 注册人数。', 'Of users who registered in the last 7 days, the share with both a successful top-up and a usage record in that period. Each user counts once.')}
            </p>
          </article>
          <article className='alerts' id='alerts'>
            <div className='row'>
              <h2>
                {l('待处理告警', 'Alerts')}{' '}
                <span className='badge danger'>
                  {r && f && v ? alerts.length : '—'}
                </span>
              </h2>
              <small>{l('自动检测', 'Automatic')}</small>
            </div>
            <div className='issues'>
              {alerts.length ? (
                alerts.map((a) => (
                  <div
                    className='alert'
                    key={isValidElement(a) ? a.key : String(a)}
                  >
                    <i className='amber' />
                    <span>{a}</span>
                  </div>
                ))
              ) : (
                <p>
                  {r && f && v
                    ? l('当前规则未发现异常', 'No active alerts')
                    : empty}
                </p>
              )}
            </div>
          </article>
          <article className='extra' id='health'>
            <div className='row'>
              <h2>{l('平台健康', 'Health')}</h2>
              <small>{l('当前节点', 'Local node')}</small>
            </div>
            <Bar index={0} name='CPU' value={v?.System?.CPUUsage} />
            <Bar
              index={2}
              name={l('内存', 'Memory')}
              value={v?.System?.MemoryUsage}
            />
            <Bar
              index={1}
              name={l('磁盘', 'Disk')}
              value={v?.System?.DiskUsage}
            />
            <Bar
              index={3}
              name={l('数据库连接池', 'DB pool')}
              value={v?.InUse}
              max={v?.MaxOpen || 1}
              description={v ? `${num(v.InUse)} / ${v.MaxOpen || '∞'}` : '—'}
            />
          </article>
          <article className='half extra' id='models'>
            <div className='row'>
              <h2>{l('模型排行', 'Model ranking')}</h2>
              <div className='ops-options' role='group' aria-label={l('排行排序', 'Sort models')}>
                {metrics.map((name, i) => (
                  <button type='button' key={name} aria-pressed={sort === i}
                    onClick={() => {
                      setAscending(sort === i ? !ascending : false)
                      setSort(i)
                    }}>
                    {name}{sort === i && (ascending ? ' ↑' : ' ↓')}
                  </button>
                ))}
              </div>
            </div>
            <p className='sort-hint' role='status'>
              {metrics[sort]} · {ascending ? l('从低到高', 'Low to high') : l('从高到低', 'High to low')}
              {models.length === 1 ? l(' · 仅 1 个模型', ' · One model') : l(' · 再点切换顺序', ' · Click again to reverse')}
            </p>
            {modelTable}
            <button
              type='button'
              className='link'
              onClick={() => open('models')}
            >
              {l('查看前 100', 'Top 100')} ↗
            </button>
          </article>
          <article className='half extra'>
            <h2>{l('高价值客户', 'Top customers')}</h2>
            <Table
              empty={empty}
              headers={[
                l('客户', 'User'),
                l('消费', 'Usage'),
                profitLabel,
                l('剩余额度', 'Balance'),
                l('明细', 'Details'),
              ]}
              rows={(r?.Customers ?? []).map((u) => {
                const cost = costs(u, reference),
                  amount = u.Quota / (r?.Unit || 1)
                return [
                  <Link
                    key={u.Entity}
                    to='/users'
                    search={{ filter: u.Label || String(u.Entity) }}
                  >
                    {u.Label || `#${u.Entity}`}
                  </Link>,
                  money(amount),
                  money(cost == null ? null : amount - cost),
                  money(u.Balance == null ? null : u.Balance / (r?.Unit || 1)),
                  u.Label ? logs(undefined, u.Label) : '—',
                ]
              })}
            />
          </article>
          <article className='all extra' id='channels'>
            <div className='row'>
              <h2>{l('上游渠道监控', 'Upstream channels')}</h2>
              <div className='ops-options' role='group' aria-label={l('渠道筛选', 'Filter channels')}>
                {[l('全部渠道', 'All'), l('仅需关注', 'Attention')].map((name, i) => (
                  <button key={name} type='button' aria-pressed={attention === (i === 1)}
                    onClick={() => setAttention(i === 1)}>{name}</button>
                ))}
              </div>
            </div>
            <Table
              empty={empty}
              headers={[
                l('渠道', 'Channel'),
                l('可用余额', 'Balance'),
                costLabel,
                l('成功率', 'Success'),
                l('平均耗时', 'Latency'),
                l('探测延迟', 'Probe'),
                l('状态', 'Status'),
                l('明细', 'Logs'),
              ]}
              rows={channels
                .filter((c) => !attention || c.status)
                .map((c) => {
                  const a = c.logs
                  return [
                    <Link key={c.Id} to='/channels' search={{ filter: c.Name }}>
                      {c.Name}
                    </Link>,
                    c.fresh ? (c.Manual?'≈ ':'')+money(c.Balance) : '—',
                    money(costs(a, reference)),
                    percent(
                      r?.ErrorsEnabled && a && a.Calls + a.Failures > 0
                        ? a.Calls / (a.Calls + a.Failures)
                        : null
                    ),
                    a?.Calls ? `${num(a.Seconds / a.Calls)} s` : '—',
                    c.TestTime ? `${num(c.ResponseTime)} ms` : '—',
                    <span key='status' className={c.status ? 'amber' : 'green'}>
                      {c.status ?? l('已启用', 'Enabled')}
                    </span>,
                    logs(undefined, undefined, c.Id),
                  ]
                })}
            />
          </article>
        </section>
        <footer>
          {bounds.from} — {bounds.to} · UTC+8 ·{' '}
          {l(
            '以消费及退款日志统计。充值为到账额度，缺失或口径不完整的数据以 — 展示。',
            'Usage net of refund logs. Top-ups show credits. Incomplete data is marked —.'
          )}
        </footer>
      </main>
      </div>
      {wall && showTop && (
        <button type='button' className='back-top' onClick={goToTop}>
          ↑ {l('返回顶部', 'Back to top')}
        </button>
      )}
      <dialog ref={dialog}>
        <div className='row'>
          <h2>
            {(
              {
                dates: periods[4],
                fund: l('资金预测', 'Forecast'),
                models: l('模型排行', 'Models'),
              } as Record<string, string>
            )[detail] ??
              labels[Number(detail)] ??
              title}
          </h2>
          <button type='button' onClick={() => dialog.current?.close()}>
            {l('关闭', 'Close')}
          </button>
        </div>
        {detail === 'dates' && (
          <form
            id='dates'
            onSubmit={(e) => {
              e.preventDefault()
              const form = new FormData(e.currentTarget)
              const from = String(form.get('from')),
                to = String(form.get('to'))
              if (
                from > to ||
                Date.parse(to) - Date.parse(from) >= 90 * 86400000
              ) {
                setDateError(true)
                return
              }
              setCustom({ from, to })
              setPeriod(4)
              dialog.current?.close()
            }}
          >
            <label>
              {l('开始日期', 'From')}
              <input
                name='from'
                type='date'
                max={today}
                required
                defaultValue={custom.from}
              />
            </label>
            <label>
              {l('结束日期', 'To')}
              <input
                name='to'
                type='date'
                max={today}
                required
                defaultValue={custom.to}
              />
            </label>
            {dateError && (
              <p role='alert'>
                {l(
                  '请选择先后顺序正确的日期，最多 90 天',
                  'Select an ordered range of up to 90 days'
                )}
              </p>
            )}
            <button type='submit' className='primary'>
              {l('应用', 'Apply')}
            </button>
          </form>
        )}
        {detail === 'fund' && (
          <p>
            {l(
              '按近七天上游成本与消费的比例估算剩余额度履约成本。仅汇总启用且 24 小时内有余额记录的渠道，任一余额缺失则不计算缺口。各渠道按独立账户估算，共用账户可能重复计入。',
              'Estimated using the last seven days’ cost ratio. All enabled channels need balances updated within 24 hours. Shared accounts can be double-counted.'
            )}
          </p>
        )}
        {detail === 'fullscreen' && (
          <p>
            {l(
              '浏览器未允许全屏，可按 F11',
              'Fullscreen unavailable. Try F11.'
            )}
          </p>
        )}
        {detail === '1' && (
          <Table
            empty={empty}
            headers={[l('支付方式', 'Method'), l('订单', 'Orders'), labels[1]]}
            rows={(r?.Payments ?? []).map((p) => [
              p.Method,
              num(p.Orders),
              p.Missing ? '—' : money(p.Credit / (r?.Unit || 1)),
            ])}
          />
        )}
        {!['dates', 'fund', 'fullscreen', '1'].includes(detail) && (
          <>
            {modelTable}
            {logs()}
          </>
        )}
      </dialog>
    </div>
  )
}
