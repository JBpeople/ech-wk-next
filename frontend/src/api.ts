import type { AppConfig, Connection, LogEntry, State } from './types'

type AppAPI = {
  GetConfig(): Promise<AppConfig>
  SaveConfig(config: AppConfig): Promise<void>
  Start(): Promise<void>
  Stop(): Promise<void>
  SetMode(mode: string): Promise<void>
  SetSystemProxy(enabled: boolean): Promise<void>
  GetState(): Promise<State>
  GetConnections(): Promise<Connection[]>
  GetLogs(): Promise<LogEntry[]>
  ClearLogs(): Promise<void>
  TestWorker(id: string): Promise<number>
}

declare global {
  interface Window {
    go?: { main?: { App?: AppAPI } }
  }
}

function app(): AppAPI {
  const api = window.go?.main?.App
  if (!api) throw new Error('桌面核心尚未连接；请通过 Wails 启动应用。')
  return api
}

export const backend = {
  getConfig: () => app().GetConfig(),
  saveConfig: (config: AppConfig) => app().SaveConfig(config),
  start: () => app().Start(),
  stop: () => app().Stop(),
  setMode: (mode: string) => app().SetMode(mode),
  setSystemProxy: (enabled: boolean) => app().SetSystemProxy(enabled),
  getState: () => app().GetState(),
  getConnections: () => app().GetConnections(),
  getLogs: () => app().GetLogs(),
  clearLogs: () => app().ClearLogs(),
  testWorker: (id: string) => app().TestWorker(id),
}
