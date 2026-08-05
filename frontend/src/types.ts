export type Mode = 'rule' | 'global' | 'direct'
export type Action = 'ECH' | 'DIRECT' | 'REJECT'
export type RuleType = 'DOMAIN' | 'DOMAIN-SUFFIX' | 'DOMAIN-KEYWORD' | 'IP-CIDR' | 'IP-CIDR6' | 'GEOIP' | 'MATCH'

export interface WorkerProfile {
  id: string
  name: string
  server: string
  serverIp: string
  token: string
  doh: string
  echDomain: string
}

export interface Rule {
  id: string
  type: RuleType
  value: string
  action: Action
  enabled: boolean
  noResolve: boolean
}

export interface AppConfig {
  version: number
  mode: Mode
  mixedListen: string
  allowLAN: boolean
  autoSystemProxy: boolean
  startWithWindows: boolean
  selectedWorkerId: string
  workers: WorkerProfile[]
  rules: Rule[]
}

export interface State {
  running: boolean
  systemProxyEnabled: boolean
  mode: Mode
  listen: string
  workerName: string
  startedAt: string
  uptimeSeconds: number
  activeConnections: number
  totalUpload: number
  totalDownload: number
}

export interface Connection {
  id: number
  source: string
  target: string
  host: string
  rule: string
  action: Action
  startedAt: string
  upload: number
  download: number
}

export interface LogEntry {
  time: string
  level: 'info' | 'warning' | 'error'
  message: string
}
