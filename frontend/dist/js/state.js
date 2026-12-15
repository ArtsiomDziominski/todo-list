// Состояние интерфейса. Данные — копия того, что вернул Go (GetData);
// после каждого действия перечитываем их целиком: так интерфейс всегда
// совпадает с тем, что лежит в файле.

import { api, errorText } from './api.js';
import { toast } from './dom.js';

const PREFS_KEY = 'tracker.ui.v2';
const PERSISTED = ['view', 'projectId', 'showDoneOnBoard', 'list', 'theme', 'autoCheckUpdates', 'autoInstallUpdates'];

export const state = {
  data: { projects: [], labels: [], tasks: [] },
  ui: {
    view: 'board', // board | list | manage
    projectId: '', // '' — все проекты
    showDoneOnBoard: false,
    list: { status: 'active', labelId: 'all', overdueOnly: false, sortDir: 'asc' },
    theme: 'system', // system | light | dark | sand | midnight
    search: '', // не сохраняется между запусками
    autoCheckUpdates: true, // проверять обновления при запуске и раз в 6 часов
    autoInstallUpdates: true, // найдено при запуске — установить и перезапуститься
    openTaskId: null,
    manageLabelId: null,
    stageOpen: {}, // id стадии задачи → раскрыта ли (переопределяет «текущая раскрыта»)
    ...loadPrefs(),
  },
};

function loadPrefs() {
  try {
    const raw = JSON.parse(localStorage.getItem(PREFS_KEY) ?? '{}');
    return Object.fromEntries(Object.entries(raw).filter(([k]) => PERSISTED.includes(k)));
  } catch {
    return {};
  }
}

function savePrefs() {
  try {
    localStorage.setItem(PREFS_KEY, JSON.stringify(Object.fromEntries(PERSISTED.map((k) => [k, state.ui[k]]))));
  } catch { /* не критично */ }
}

let renderer = () => {};
export const setRenderer = (fn) => { renderer = fn; };

export function render() {
  savePrefs();
  renderer();
}

export function setUI(patch) {
  Object.assign(state.ui, patch);
  render();
}

export function setListFilter(patch) {
  state.ui.list = { ...state.ui.list, ...patch };
  render();
}

export async function reload() {
  state.data = await api.GetData();
  sanitize();
  render();
}

/**
 * Выполняет действие бэкенда, перечитывает данные, ошибки показывает тостом.
 * Возвращает { ok, value }.
 */
export async function run(action) {
  try {
    const value = await action();
    await reload();
    return { ok: true, value };
  } catch (e) {
    toast(errorText(e), 'error');
    try { await reload(); } catch { /* уже показали ошибку */ }
    return { ok: false };
  }
}

// убираем ссылки на то, чего больше нет
function sanitize() {
  const { ui, data } = state;
  if (ui.projectId && !data.projects.some((p) => p.id === ui.projectId)) ui.projectId = '';
  if (ui.openTaskId && !data.tasks.some((t) => t.id === ui.openTaskId)) ui.openTaskId = null;
  if (ui.manageLabelId && !data.labels.some((l) => l.id === ui.manageLabelId)) ui.manageLabelId = null;
  if (ui.list.labelId !== 'all' && !data.labels.some((l) => l.id === ui.list.labelId)) {
    ui.list = { ...ui.list, labelId: 'all' };
  }
}
