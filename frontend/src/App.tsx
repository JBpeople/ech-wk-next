import { useEffect, useMemo, useRef, useState } from 'react'
import { backend } from './api'
import type { Action, AppConfig, Connection, LogEntry, Mode, Rule, RuleType, State, WorkerProfile } from './types'

type Page = 'overview' | 'nodes' | 'rules' | 'connections' | 'logs' | 'settings'
type Sample = { up: number; down: number }

const nav: Array<{ id: Page; label: string; glyph: string }> = [
  { id: 'overview', label: '概览', glyph: '◫' },
  { id: 'nodes', label: '节点', glyph: '◇' },
  { id: 'rules', label: '规则', glyph: '≋' },
  { id: 'connections', label: '连接', glyph: '⇄' },
  { id: 'logs', label: '日志', glyph: '⌁' },
  { id: 'settings', label: '设置', glyph: '⚙' },
]

const emptyState: State = {
  running: false, systemProxyEnabled: false, mode: 'rule', listen: '', workerName: '',
  startedAt: '', uptimeSeconds: 0, activeConnections: 0, totalUpload: 0, totalDownload: 0,
}

function uid(prefix: string) {
  return `${prefix}-${crypto.randomUUID?.() ?? `${Date.now()}-${Math.random()}`}`
}

function formatBytes(value: number) {
  if (value < 1024) return `${value} B`
  if (value < 1024 ** 2) return `${(value / 1024).toFixed(1)} KB`
  if (value < 1024 ** 3) return `${(value / 1024 ** 2).toFixed(1)} MB`
  return `${(value / 1024 ** 3).toFixed(2)} GB`
}

function formatDuration(seconds: number) {
  const hours = Math.floor(seconds / 3600)
  const minutes = Math.floor((seconds % 3600) / 60)
  const rest = seconds % 60
  return [hours, minutes, rest].map((n) => String(n).padStart(2, '0')).join(':')
}

export default function App() {
  const [page, setPage] = useState<Page>('overview')
  const [config, setConfig] = useState<AppConfig | null>(null)
  const [state, setState] = useState<State>(emptyState)
  const [connections, setConnections] = useState<Connection[]>([])
  const [logs, setLogs] = useState<LogEntry[]>([])
  const [samples, setSamples] = useState<Sample[]>(Array.from({ length: 24 }, () => ({ up: 0, down: 0 })))
  const [busy, setBusy] = useState(false)
  const [toast, setToast] = useState<{ type: 'ok' | 'error'; text: string } | null>(null)
  const previousTotals = useRef<{ up: number; down: number; time: number } | null>(null)

  const notify = (text: string, type: 'ok' | 'error' = 'ok') => {
    setToast({ text, type })
    window.setTimeout(() => setToast(null), 3200)
  }

  const refresh = async () => {
    const [nextState, nextConnections, nextLogs] = await Promise.all([
      backend.getState(), backend.getConnections(), backend.getLogs(),
    ])
    setState(nextState)
    setConnections(nextConnections ?? [])
    setLogs(nextLogs ?? [])
    const now = Date.now()
    const previous = previousTotals.current
    if (previous) {
      const elapsed = Math.max((now - previous.time) / 1000, 0.25)
      const next = {
        up: Math.max(0, (nextState.totalUpload - previous.up) / elapsed),
        down: Math.max(0, (nextState.totalDownload - previous.down) / elapsed),
      }
      setSamples((items) => [...items.slice(-23), next])
    }
    previousTotals.current = { up: nextState.totalUpload, down: nextState.totalDownload, time: now }
  }

  useEffect(() => {
    Promise.all([backend.getConfig(), refresh()])
      .then(([nextConfig]) => setConfig(nextConfig))
      .catch((error) => notify(String(error), 'error'))
    const timer = window.setInterval(() => refresh().catch(() => undefined), 1000)
    return () => window.clearInterval(timer)
  }, [])

  const save = async (nextConfig = config) => {
    if (!nextConfig) return
    setBusy(true)
    try {
      await backend.saveConfig(nextConfig)
      const stored = await backend.getConfig()
      setConfig(stored)
      await refresh()
      notify('配置已保存')
    } catch (error) {
      notify(String(error), 'error')
    } finally {
      setBusy(false)
    }
  }

  const toggleRunning = async () => {
    if (!config) return
    setBusy(true)
    try {
      if (state.running) await backend.stop()
      else { await backend.saveConfig(config); await backend.start() }
      await refresh()
      notify(state.running ? '代理已停止' : '代理已启动')
    } catch (error) {
      notify(String(error), 'error')
    } finally { setBusy(false) }
  }

  const applyMode = async (mode: Mode) => {
    if (!config || config.mode === mode) return
    const next = { ...config, mode }
    setConfig(next)
    setBusy(true)
    try {
      await backend.saveConfig(next)
      await refresh()
    } catch (error) { notify(String(error), 'error') }
    finally { setBusy(false) }
  }

  const toggleSystemProxy = async () => {
    setBusy(true)
    try {
      await backend.setSystemProxy(!state.systemProxyEnabled)
      await refresh()
    } catch (error) { notify(String(error), 'error') }
    finally { setBusy(false) }
  }

  const currentRates = samples[samples.length - 1]
  const selectedWorker = config?.workers.find((worker) => worker.id === config.selectedWorkerId) ?? config?.workers[0]

  if (!config) {
    return <div className="boot"><div className="logo-mark">E</div><div>正在连接代理核心…</div></div>
  }

  return (
    <div className="app-shell">
      <aside className="sidebar">
        <div className="brand"><div className="logo-mark small">E</div><div><b>ECH Workers</b><span>NEXT · WINDOWS</span></div></div>
        <nav>{nav.map((item) => (
          <button key={item.id} className={page === item.id ? 'active' : ''} onClick={() => setPage(item.id)}>
            <span className="nav-glyph">{item.glyph}</span>{item.label}
            {item.id === 'connections' && connections.length > 0 && <em>{connections.length}</em>}
          </button>
        ))}</nav>
        <div className="sidebar-status">
          <span className={`status-dot ${state.running ? 'online' : ''}`} />
          <div><b>{state.running ? '核心运行中' : '核心已停止'}</b><span>{state.listen || config.mixedListen}</span></div>
        </div>
        <button className={`power-button ${state.running ? 'stop' : ''}`} disabled={busy} onClick={toggleRunning}>
          <span>⏻</span>{state.running ? '停止服务' : '启动服务'}
        </button>
      </aside>

      <main className="content">
        <header className="topbar">
          <div><h1>{nav.find((item) => item.id === page)?.label}</h1><p>{pageSubtitle(page)}</p></div>
          <div className="top-actions">
            <button className={`proxy-toggle ${state.systemProxyEnabled ? 'on' : ''}`} onClick={toggleSystemProxy} disabled={busy || !state.running}>
              <span /><div><small>系统代理</small><b>{state.systemProxyEnabled ? '已开启' : '已关闭'}</b></div>
            </button>
          </div>
        </header>

        {page === 'overview' && <Overview state={state} config={config} worker={selectedWorker} samples={samples} rates={currentRates} applyMode={applyMode} />}
        {page === 'nodes' && <Nodes config={config} setConfig={setConfig} save={save} notify={notify} busy={busy} />}
        {page === 'rules' && <Rules config={config} setConfig={setConfig} save={save} busy={busy} />}
        {page === 'connections' && <Connections items={connections} />}
        {page === 'logs' && <Logs entries={logs} onClear={async () => { await backend.clearLogs(); setLogs([]) }} />}
        {page === 'settings' && <Settings config={config} setConfig={setConfig} save={save} busy={busy} />}
      </main>
      {toast && <div className={`toast ${toast.type}`}>{toast.type === 'ok' ? '✓' : '!'} {toast.text}</div>}
    </div>
  )
}

function pageSubtitle(page: Page) {
  return ({
    overview: '运行状态与实时流量', nodes: '管理 ECH Workers 出口', rules: '流量从上到下依次匹配',
    connections: '查看当前活动连接和命中规则', logs: '核心运行记录', settings: 'Windows 客户端与网络设置',
  } as const)[page]
}

function Overview({ state, config, worker, samples, rates, applyMode }: {
  state: State; config: AppConfig; worker?: WorkerProfile; samples: Sample[]; rates: Sample; applyMode: (mode: Mode) => void
}) {
  const max = Math.max(1, ...samples.flatMap((sample) => [sample.up, sample.down]))
  return <section className="page-grid overview-grid">
    <div className={`hero-card ${state.running ? 'running' : ''}`}>
      <div className="hero-orbit"><div className="hero-core">{state.running ? 'ON' : 'OFF'}</div></div>
      <div className="hero-copy"><span>CORE STATUS</span><h2>{state.running ? '连接已保护' : '服务未运行'}</h2><p>{state.running ? `${state.workerName} · 已运行 ${formatDuration(state.uptimeSeconds)}` : '启动服务后即可接管系统代理流量'}</p></div>
      <div className="hero-badges"><span>{config.mode.toUpperCase()}</span><span>{config.mixedListen}</span></div>
    </div>

    <div className="card traffic-card">
      <div className="card-title"><div><span>实时流量</span><small>最近 24 秒</small></div><div className="legend"><span className="down">↓ {formatBytes(rates.down)}/s</span><span className="up">↑ {formatBytes(rates.up)}/s</span></div></div>
      <div className="chart">{samples.map((sample, index) => <div className="chart-column" key={index}>
        <i className="bar down" style={{ height: `${Math.max(2, sample.down / max * 100)}%` }} />
        <i className="bar up" style={{ height: `${Math.max(2, sample.up / max * 100)}%` }} />
      </div>)}</div>
    </div>

    <div className="metric-card"><span className="metric-icon green">⇄</span><div><small>活动连接</small><b>{state.activeConnections}</b><p>当前会话</p></div></div>
    <div className="metric-card"><span className="metric-icon blue">↓</span><div><small>累计下载</small><b>{formatBytes(state.totalDownload)}</b><p>本次运行</p></div></div>
    <div className="metric-card"><span className="metric-icon violet">↑</span><div><small>累计上传</small><b>{formatBytes(state.totalUpload)}</b><p>本次运行</p></div></div>

    <div className="card mode-card">
      <div className="card-title"><div><span>运行模式</span><small>切换后核心会自动重载</small></div></div>
      <div className="mode-switch">
        {([['rule', '规则', '按规则决定出口'], ['global', '全局', '全部流量走 ECH'], ['direct', '直连', '不使用代理']] as const).map(([id, label, tip]) =>
          <button key={id} className={config.mode === id ? 'active' : ''} onClick={() => applyMode(id)}><b>{label}</b><span>{tip}</span></button>)}
      </div>
    </div>
    <div className="card node-summary">
      <div className="card-title"><div><span>当前出口</span><small>ECH Worker</small></div><i className="node-live" /></div>
      <h3>{worker?.name || '未配置'}</h3><p>{worker?.server || '请前往节点页面完成配置'}</p>
      <div className="node-meta"><span>ECH <b>开启</b></span><span>DoH <b>{worker?.doh ? '就绪' : '未配置'}</b></span></div>
    </div>
  </section>
}

function Nodes({ config, setConfig, save, notify, busy }: {
  config: AppConfig; setConfig: (value: AppConfig) => void; save: (value?: AppConfig) => Promise<void>;
  notify: (text: string, type?: 'ok' | 'error') => void; busy: boolean
}) {
  const [latency, setLatency] = useState<Record<string, string>>({})
  const update = (id: string, patch: Partial<WorkerProfile>) => setConfig({ ...config, workers: config.workers.map((worker) => worker.id === id ? { ...worker, ...patch } : worker) })
  const add = () => {
    const worker: WorkerProfile = { id: uid('worker'), name: `节点 ${config.workers.length + 1}`, server: '', serverIp: '', token: '', doh: 'https://dns.alidns.com/dns-query', echDomain: 'cloudflare-ech.com' }
    setConfig({ ...config, workers: [...config.workers, worker], selectedWorkerId: worker.id })
  }
  const test = async (id: string) => {
    setLatency((items) => ({ ...items, [id]: '测试中' }))
    try { await backend.saveConfig(config); const value = await backend.testWorker(id); setLatency((items) => ({ ...items, [id]: `${value} ms` })) }
    catch (error) { setLatency((items) => ({ ...items, [id]: '失败' })); notify(String(error), 'error') }
  }
  return <section className="stack-page">
    <div className="section-toolbar"><div><b>{config.workers.length} 个节点</b><span>选中的节点作为 ECH 出口</span></div><button className="secondary" onClick={add}>＋ 添加节点</button></div>
    <div className="node-list">{config.workers.map((worker) => <article className={`node-editor ${config.selectedWorkerId === worker.id ? 'selected' : ''}`} key={worker.id}>
      <button className="select-node" onClick={() => setConfig({ ...config, selectedWorkerId: worker.id })}><span>{config.selectedWorkerId === worker.id ? '✓' : ''}</span></button>
      <div className="node-fields">
        <div className="node-heading"><input className="plain-input" value={worker.name} onChange={(event) => update(worker.id, { name: event.target.value })} /><span className={`latency ${latency[worker.id] === '失败' ? 'failed' : ''}`}>{latency[worker.id] || '未测速'}</span></div>
        <div className="form-grid cols-2"><Field label="Worker 地址"><input value={worker.server} placeholder="your-worker.workers.dev:443" onChange={(event) => update(worker.id, { server: event.target.value })} /></Field><Field label="优选 IP / 域名"><input value={worker.serverIp} placeholder="可选" onChange={(event) => update(worker.id, { serverIp: event.target.value })} /></Field><Field label="ECH 查询域名"><input value={worker.echDomain} onChange={(event) => update(worker.id, { echDomain: event.target.value })} /></Field><Field label="DoH 服务"><input value={worker.doh} onChange={(event) => update(worker.id, { doh: event.target.value })} /></Field><Field label="Token"><input type="password" value={worker.token} placeholder="可选" onChange={(event) => update(worker.id, { token: event.target.value })} /></Field></div>
      </div>
      <div className="node-actions"><button onClick={() => test(worker.id)}>测速</button><button className="danger-link" disabled={config.workers.length === 1} onClick={() => setConfig({ ...config, workers: config.workers.filter((item) => item.id !== worker.id), selectedWorkerId: config.selectedWorkerId === worker.id ? config.workers.find((item) => item.id !== worker.id)?.id ?? '' : config.selectedWorkerId })}>删除</button></div>
    </article>)}</div>
    <FooterSave busy={busy} onSave={() => save()} />
  </section>
}

function Rules({ config, setConfig, save, busy }: { config: AppConfig; setConfig: (value: AppConfig) => void; save: (value?: AppConfig) => Promise<void>; busy: boolean }) {
  const setRules = (rules: Rule[]) => setConfig({ ...config, rules })
  const update = (id: string, patch: Partial<Rule>) => setRules(config.rules.map((rule) => rule.id === id ? { ...rule, ...patch } : rule))
  const move = (index: number, direction: -1 | 1) => {
    const next = [...config.rules], target = index + direction
    if (target < 0 || target >= next.length) return
    ;[next[index], next[target]] = [next[target], next[index]]
    setRules(next)
  }
  const add = () => setRules([...config.rules, { id: uid('rule'), type: 'DOMAIN-SUFFIX', value: '', action: 'ECH', enabled: true, noResolve: false }])
  return <section className="stack-page">
    <div className="rule-hint"><span>i</span><p>规则由上到下匹配，命中后立即停止。建议始终把 <b>MATCH</b> 放在最后。</p><button onClick={add}>＋ 新建规则</button></div>
    <div className="rules-table">
      <div className="rule-row rule-header"><span>#</span><span>启用</span><span>类型</span><span>匹配内容</span><span>出口</span><span>操作</span></div>
      {config.rules.map((rule, index) => <div className={`rule-row ${!rule.enabled ? 'disabled' : ''}`} key={rule.id}>
        <span className="rule-index">{index + 1}</span><label className="mini-switch"><input type="checkbox" checked={rule.enabled} onChange={(event) => update(rule.id, { enabled: event.target.checked })} /><i /></label>
        <select value={rule.type} onChange={(event) => update(rule.id, { type: event.target.value as RuleType })}>{['DOMAIN', 'DOMAIN-SUFFIX', 'DOMAIN-KEYWORD', 'IP-CIDR', 'IP-CIDR6', 'GEOIP', 'MATCH'].map((type) => <option key={type}>{type}</option>)}</select>
        <input value={rule.value} disabled={rule.type === 'MATCH'} placeholder={rule.type === 'GEOIP' ? 'CN' : 'example.com'} onChange={(event) => update(rule.id, { value: event.target.value })} />
        <select className={`action ${rule.action.toLowerCase()}`} value={rule.action} onChange={(event) => update(rule.id, { action: event.target.value as Action })}><option>ECH</option><option>DIRECT</option><option>REJECT</option></select>
        <div className="row-actions"><button title="上移" onClick={() => move(index, -1)}>↑</button><button title="下移" onClick={() => move(index, 1)}>↓</button><button title="删除" onClick={() => setRules(config.rules.filter((item) => item.id !== rule.id))}>×</button></div>
      </div>)}
    </div>
    <FooterSave busy={busy} onSave={() => save()} />
  </section>
}

function Connections({ items }: { items: Connection[] }) {
  return <section className="stack-page"><div className="connection-summary"><div><small>活动连接</small><b>{items.length}</b></div><div><small>代理连接</small><b>{items.filter((item) => item.action === 'ECH').length}</b></div><div><small>直连</small><b>{items.filter((item) => item.action === 'DIRECT').length}</b></div></div>
    <div className="connection-table"><div className="connection-row header"><span>目标</span><span>命中规则</span><span>出口</span><span>流量</span><span>开始时间</span></div>{items.length === 0 ? <Empty title="暂无活动连接" text="启动系统代理并访问网络后，连接会显示在这里。" /> : items.map((item) => <div className="connection-row" key={item.id}><span><b>{item.host}</b><small>{item.target}</small></span><span className="rule-name">{item.rule}</span><span><i className={`route-tag ${item.action.toLowerCase()}`}>{item.action}</i></span><span><b>↓ {formatBytes(item.download)}</b><small>↑ {formatBytes(item.upload)}</small></span><span>{item.startedAt}</span></div>)}</div>
  </section>
}

function Logs({ entries, onClear }: { entries: LogEntry[]; onClear: () => void }) {
  const [filter, setFilter] = useState<'all' | LogEntry['level']>('all')
  const shown = useMemo(() => filter === 'all' ? entries : entries.filter((entry) => entry.level === filter), [entries, filter])
  return <section className="stack-page logs-page"><div className="log-toolbar"><div className="filter-tabs">{(['all', 'info', 'warning', 'error'] as const).map((value) => <button className={filter === value ? 'active' : ''} onClick={() => setFilter(value)} key={value}>{value === 'all' ? '全部' : value}</button>)}</div><button className="secondary" onClick={onClear}>清空日志</button></div><div className="log-console">{shown.length === 0 ? <Empty title="暂无日志" text="核心事件会实时显示在这里。" /> : shown.map((entry, index) => <div className={`log-line ${entry.level}`} key={`${entry.time}-${index}`}><time>{entry.time}</time><i>{entry.level.toUpperCase()}</i><span>{entry.message}</span></div>)}</div></section>
}

function Settings({ config, setConfig, save, busy }: { config: AppConfig; setConfig: (value: AppConfig) => void; save: (value?: AppConfig) => Promise<void>; busy: boolean }) {
  return <section className="stack-page settings-page"><div className="settings-card"><div className="settings-heading"><span>网络入口</span><small>本机应用连接到这里</small></div><div className="form-grid cols-2"><Field label="混合代理监听地址"><input value={config.mixedListen} onChange={(event) => setConfig({ ...config, mixedListen: event.target.value })} /></Field></div><SettingToggle title="允许局域网连接" text="开启后可以监听非 127.0.0.1 地址，请同时配置 Windows 防火墙。" checked={config.allowLAN} onChange={(value) => setConfig({ ...config, allowLAN: value })} /></div><div className="settings-card"><div className="settings-heading"><span>Windows 集成</span><small>启动与系统代理行为</small></div><SettingToggle title="启动代理后自动开启系统代理" text="停止服务或退出程序时会恢复原来的系统代理设置。" checked={config.autoSystemProxy} onChange={(value) => setConfig({ ...config, autoSystemProxy: value })} /><SettingToggle title="开机启动" text="登录 Windows 后在后台启动 ECH Workers Next。" checked={config.startWithWindows} onChange={(value) => setConfig({ ...config, startWithWindows: value })} /></div><FooterSave busy={busy} onSave={() => save()} /></section>
}

function Field({ label, children }: { label: string; children: React.ReactNode }) { return <label className="field"><span>{label}</span>{children}</label> }
function FooterSave({ busy, onSave }: { busy: boolean; onSave: () => void }) { return <div className="save-footer"><span>更改会保存到当前 Windows 用户配置中</span><button className="primary" disabled={busy} onClick={onSave}>{busy ? '正在应用…' : '保存并应用'}</button></div> }
function SettingToggle({ title, text, checked, onChange }: { title: string; text: string; checked: boolean; onChange: (value: boolean) => void }) { return <div className="setting-toggle"><div><b>{title}</b><span>{text}</span></div><label className="switch"><input type="checkbox" checked={checked} onChange={(event) => onChange(event.target.checked)} /><i /></label></div> }
function Empty({ title, text }: { title: string; text: string }) { return <div className="empty"><span>⌁</span><b>{title}</b><p>{text}</p></div> }
