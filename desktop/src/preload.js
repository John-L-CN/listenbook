'use strict'

const { contextBridge, ipcRenderer } = require('electron')

// 只暴露只读信息与两个受控动作，渲染进程不开 Node 能力
contextBridge.exposeInMainWorld('listenbook', {
  getInfo: () => ipcRenderer.invoke('listenbook:info'),
  openDataDir: () => ipcRenderer.invoke('listenbook:open-path', 'data'),
  openLogs: () => ipcRenderer.invoke('listenbook:open-path', 'logs')
})
