// Левая плитка: разделы, фильтр по проекту, «Новая задача».

import { h } from '../dom.js';
import { state, setUI } from '../state.js';
import { createProject, createTask } from '../flows.js';
import { isOverdue } from '../model.js';
import { confirmLeaveLabelEditor } from './manage.js';
import { resetSettings } from './settings.js';
import { updates, installUpdate } from '../updates.js';

const SECTIONS = [
  { key: 'board', label: 'Доска', icon: '▦' },
  { key: 'list', label: 'Список', icon: '☰' },
  { key: 'archive', label: 'Архив', icon: '✓' },
  { key: 'manage', label: 'Проекты и метки', icon: '◇' },
  { key: 'settings', label: 'Настройки', icon: '⚙' },
];

export const THEMES = [
  { key: 'system', label: 'Как в системе', icon: '◐' },
  { key: 'light', label: 'Светлая', icon: '☀' },
  { key: 'dark', label: 'Тёмная', icon: '☾' },
  { key: 'sand', label: 'Песок — тёплая светлая', icon: '◒' },
  { key: 'midnight', label: 'Полночь — тёмно-синяя', icon: '✦' },
];

const activeSection = () => {
  const { view, list } = state.ui;
  if (view === 'list' && list.status === 'done') return 'archive';
  return view;
};

async function go(key) {
  if (!(await confirmLeaveLabelEditor())) return;
  const { list } = state.ui;
  if (key === 'archive') setUI({ view: 'list', list: { ...list, status: 'done', overdueOnly: false } });
  else if (key === 'list') setUI({ view: 'list', list: list.status === 'done' ? { ...list, status: 'active' } : list });
  else {
    if (key === 'settings') resetSettings();
    setUI({ view: key });
  }
}

export function renderNav() {
  const current = activeSection();
  const active = state.data.tasks.filter((t) => t.status !== 'done');
  const countIn = (pid) => active.filter((t) => !pid || t.projectId === pid).length;
  const overdueIn = (pid) => active.filter((t) => (!pid || t.projectId === pid) && isOverdue(t)).length;

  const projectBtn = (id, name) => h('button', {
    class: `proj-btn${state.ui.projectId === id ? ' active' : ''}`,
    onclick: () => setUI({ projectId: id }),
  },
  h('span', { class: 'proj-name' }, name),
  overdueIn(id) ? h('span', { class: 'count overdue', title: 'Просрочено' }, overdueIn(id)) : null,
  h('span', { class: 'count' }, countIn(id)));

  return h('aside', { class: 'tile nav-tile' },
    h('div', { class: 'brand' }, h('span', { class: 'brand-mark' }, '◆'), 'Трекер'),
    h('button', { class: 'btn primary wide', onclick: () => createTask() }, '+ Новая задача'),
    h('div', { class: 'search' },
      h('input', {
        type: 'search', id: 'search', class: 'search-input', placeholder: 'Поиск  (Ctrl+F)', value: state.ui.search,
        'aria-label': 'Поиск по задачам', dataset: { keep: 'search' },
        oninput: (e) => setUI({ search: e.target.value }),
        onkeydown: (e) => { if (e.key === 'Escape' && e.target.value) { e.stopPropagation(); setUI({ search: '' }); } },
      })),
    h('nav', { class: 'nav-sections' }, SECTIONS.map((s) => h('button', {
      class: `nav-btn${current === s.key ? ' active' : ''}`,
      onclick: () => go(s.key),
    }, h('span', { class: 'nav-icon' }, s.icon), s.label))),
    h('div', { class: 'nav-head' },
      h('span', null, 'Проекты'),
      h('button', { class: 'icon-btn', title: 'Новый проект', onclick: createProject }, '+')),
    h('div', { class: 'proj-list', dataset: { scroll: 'projects' } },
      projectBtn('', 'Все проекты'),
      state.data.projects.map((p) => projectBtn(p.id, p.name)),
      !state.data.projects.length && h('div', { class: 'hint' }, 'Проектов пока нет — создайте первый.')),
    h('div', { class: 'nav-foot' },
      updates.info?.available && h('div', { class: 'update-banner' },
        h('div', null, h('b', null, `Версия ${updates.info.latest}`), ' готова'),
        h('button', { class: 'btn primary small', disabled: updates.installing, onclick: () => installUpdate() },
          updates.installing ? 'Обновляю…' : 'Обновить')),
      h('div', { class: 'nav-head' }, h('span', null, 'Тема')),
      h('div', { class: 'theme-picker', role: 'radiogroup', 'aria-label': 'Тема' }, THEMES.map((t) => h('button', {
        class: `theme-btn${state.ui.theme === t.key ? ' active' : ''}`,
        title: t.label, role: 'radio', 'aria-checked': String(state.ui.theme === t.key),
        onclick: () => setUI({ theme: t.key }),
      }, t.icon)))),
  );
}
