// Настройки: автозапуск с Windows, тема, где лежат данные.

import { h, toast } from '../dom.js';
import { api, errorText } from '../api.js';
import { state, setUI, render } from '../state.js';
import { THEMES } from './nav.js';

let settings = null; // ответ GetSettings; грузим при входе на экран
let loading = false;

async function load() {
  if (loading) return;
  loading = true;
  try {
    settings = await api.GetSettings();
  } catch (e) {
    toast(errorText(e), 'error');
  } finally {
    loading = false;
    render();
  }
}

/** Сбросить кеш, чтобы при следующем входе прочитать заново. */
export const resetSettings = () => { settings = null; };

async function setAutostart(enabled, minimized) {
  try {
    settings = await api.SetAutostart(enabled, minimized);
    toast(enabled ? 'Приложение будет запускаться вместе с Windows' : 'Автозапуск выключен', 'success');
  } catch (e) {
    toast(errorText(e), 'error');
  }
  render();
}

function toggle({ checked, disabled, onchange, label }) {
  return h('label', { class: `switch${disabled ? ' disabled' : ''}` },
    h('input', { type: 'checkbox', role: 'switch', checked, disabled, 'aria-label': label, onchange: (e) => onchange(e.target.checked) }),
    h('span', { class: 'switch-track' }, h('span', { class: 'switch-thumb' })));
}

function row(title, text, control) {
  return h('div', { class: 'setting-row' },
    h('div', { class: 'setting-text' }, h('div', { class: 'setting-title' }, title), text && h('div', { class: 'muted small' }, text)),
    control);
}

export function renderSettings() {
  if (!settings) load();
  const s = settings;

  const startup = h('section', { class: 'tile settings-tile' },
    h('h2', null, 'Запуск'),
    !s ? h('div', { class: 'hint' }, 'Загрузка…') : [
      row('Запускать вместе с Windows',
        s.autostartSupported ? 'Трекер откроется сам после входа в Windows.' : 'Доступно только в Windows.',
        toggle({ label: 'Автозапуск', checked: s.autostart, disabled: !s.autostartSupported, onchange: (on) => setAutostart(on, s.autostartMinimized || !s.autostart) })),
      row('Открывать свёрнутым',
        'При автозапуске окно появится на панели задач, не перекрывая остальные.',
        toggle({ label: 'Открывать свёрнутым', checked: s.autostartMinimized, disabled: !s.autostart, onchange: (min) => setAutostart(true, min) })),
      s.autostartStale && h('div', { class: 'note warn' },
        'Запись автозапуска указывает на другой exe (программу перенесли или запускаете другую копию). ',
        h('button', { class: 'link-btn', onclick: () => setAutostart(true, s.autostartMinimized) }, 'Обновить на этот exe')),
    ]);

  const look = h('section', { class: 'tile settings-tile' },
    h('h2', null, 'Оформление'),
    h('div', { class: 'theme-cards', role: 'radiogroup', 'aria-label': 'Тема' }, THEMES.map((t) => h('button', {
      class: `theme-card${state.ui.theme === t.key ? ' active' : ''}`,
      role: 'radio',
      'aria-checked': String(state.ui.theme === t.key),
      dataset: { preview: t.key },
      onclick: () => setUI({ theme: t.key }),
    }, h('span', { class: 'theme-swatch' }, h('i'), h('i'), h('i')), h('span', null, t.icon, ' ', t.label)))));

  const data = h('section', { class: 'tile settings-tile' },
    h('h2', null, 'Данные'),
    row('Файл с задачами', s?.dataPath ?? '…',
      h('button', { class: 'btn', onclick: () => api.OpenDataFolder().catch((e) => toast(errorText(e), 'error')) }, 'Показать в папке')),
    h('div', { class: 'muted small' }, 'Все проекты, метки и задачи хранятся в одном JSON-файле. Чтобы сделать резервную копию, скопируйте его.'),
    h('div', { class: 'muted small' }, `Версия ${s?.version ?? '…'} · Горячие клавиши: Ctrl+N — новая задача, Ctrl+F — поиск, Esc — закрыть карточку`));

  return [
    h('div', { class: 'view-head' }, h('h1', null, 'Настройки')),
    h('div', { class: 'settings-grid' }, startup, look, data),
  ];
}
