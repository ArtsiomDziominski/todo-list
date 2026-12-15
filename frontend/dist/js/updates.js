// Обновления из GitHub Releases. Проверка — при запуске и раз в 6 часов
// (если включена). Автоустановка — только при запуске: пока вы работаете,
// приложение само не перезапускается, а показывает плашку «Обновить».

import { api, errorText } from './api.js';
import { toast, confirmDialog } from './dom.js';
import { state, render } from './state.js';

export const updates = {
  info: null, // UpdateInfo из Go
  checking: false,
  installing: false,
  error: '',
  checkedAt: null,
};

const SIX_HOURS = 6 * 60 * 60 * 1000;

export async function checkForUpdates({ silent = false } = {}) {
  if (updates.checking || updates.installing) return updates.info;
  updates.checking = true;
  updates.error = '';
  render();
  try {
    updates.info = await api.CheckUpdate();
    updates.checkedAt = new Date();
    if (!silent) {
      if (updates.info.devBuild) toast('Это сборка для разработки — она не обновляется');
      else if (!updates.info.available) toast(`Установлена последняя версия (${updates.info.current})`, 'success');
    }
  } catch (e) {
    updates.error = `Не удалось проверить: ${errorText(e)}`;
    if (!silent) toast(updates.error, 'error');
  } finally {
    updates.checking = false;
    render();
  }
  return updates.info;
}

/** auto=true — установка при запуске, без вопроса. */
export async function installUpdate({ auto = false } = {}) {
  const info = updates.info;
  if (!info?.available || updates.installing) return;
  if (!auto) {
    const ok = await confirmDialog({
      title: `Обновить до версии ${info.latest}?`,
      message: 'Приложение скачает новую версию, проверит её контрольную сумму и перезапустится. Задачи сохранены — ничего не потеряется.',
      okText: 'Обновить и перезапустить',
    });
    if (!ok) return;
  }
  updates.installing = true;
  render();
  toast(`Скачиваю версию ${info.latest}…`);
  try {
    await api.InstallUpdate(auto);
    toast('Обновление установлено — перезапуск…', 'success');
    // приложение закроется само, новая версия откроется следом
  } catch (e) {
    updates.installing = false;
    updates.error = `Не удалось обновить: ${errorText(e)}`;
    toast(updates.error, 'error');
    render();
  }
}

export function openReleasePage() {
  if (updates.info?.pageUrl) api.OpenReleasePage(updates.info.pageUrl).catch((e) => toast(errorText(e), 'error'));
}

/** Вызывается один раз после загрузки данных. */
export async function startUpdateChecks() {
  if (state.ui.autoCheckUpdates) {
    const info = await checkForUpdates({ silent: true });
    if (info?.available && state.ui.autoInstallUpdates) await installUpdate({ auto: true });
  }
  setInterval(() => {
    if (state.ui.autoCheckUpdates && !updates.installing) checkForUpdates({ silent: true });
  }, SIX_HOURS);
}
