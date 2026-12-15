// Маленький DOM-помощник, тосты и модальные окна.

const PROPS = new Set(['value', 'checked', 'disabled', 'selected', 'hidden', 'draggable', 'open', 'indeterminate']);

/** h('div', {class: 'x', onclick}, 'текст', child, [дети], null) */
export function h(tag, props, ...children) {
  const el = document.createElement(tag);
  for (const [k, v] of Object.entries(props ?? {})) {
    if (v === undefined || v === null || v === false) continue;
    if (k === 'class') el.className = v;
    else if (k === 'style' && typeof v === 'object') Object.assign(el.style, v);
    else if (k === 'dataset') Object.assign(el.dataset, v);
    else if (k.startsWith('on') && typeof v === 'function') el.addEventListener(k.slice(2).toLowerCase(), v);
    else if (PROPS.has(k)) el[k] = v;
    else el.setAttribute(k, v === true ? '' : String(v));
  }
  append(el, children);
  return el;
}

function append(el, children) {
  for (const c of children) {
    if (c === null || c === undefined || c === false) continue;
    if (Array.isArray(c)) append(el, c);
    else el.append(c instanceof Node ? c : String(c));
  }
}

// ---------- тосты ----------

let toastBox;
export function toast(message, kind = 'info') {
  if (!toastBox) {
    toastBox = h('div', { class: 'toasts', role: 'status', 'aria-live': 'polite' });
    document.body.append(toastBox);
  }
  const t = h('div', { class: `toast ${kind}` }, message);
  toastBox.append(t);
  setTimeout(() => t.classList.add('out'), kind === 'error' ? 5000 : 2600);
  setTimeout(() => t.remove(), kind === 'error' ? 5400 : 3000);
}

// ---------- модальные окна ----------

function openDialog(build) {
  return new Promise((resolve) => {
    let result = null;
    const dlg = h('dialog', { class: 'dlg' });
    const close = (value) => { result = value; dlg.close(); };
    dlg.append(build(close));
    dlg.addEventListener('close', () => { dlg.remove(); resolve(result); });
    dlg.addEventListener('click', (e) => { if (e.target === dlg) close(null); }); // клик по фону
    document.body.append(dlg);
    dlg.showModal();
    (dlg.querySelector('[autofocus]') ?? dlg.querySelector('input, textarea, select, button.primary'))?.focus();
  });
}

export const dialogOpen = () => !!document.querySelector('dialog[open]');

/** Да/нет. Возвращает true только при явном подтверждении. */
export async function confirmDialog({ title, message, details, okText = 'OK', cancelText = 'Отмена', danger = false }) {
  const ok = await openDialog((close) => h('div', { class: 'dlg-body' },
    h('h2', null, title),
    message && h('p', { class: 'dlg-text' }, message),
    details,
    h('div', { class: 'dlg-actions' },
      h('button', { type: 'button', class: 'btn', onclick: () => close(false) }, cancelText),
      h('button', { type: 'button', class: `btn ${danger ? 'danger' : 'primary'}`, autofocus: true, onclick: () => close(true) }, okText),
    ),
  ));
  return ok === true;
}

/**
 * Форма в модальном окне. fields: [{name, label, type: text|date|textarea|select,
 * value, options: [{value, label}], required, placeholder, hint}].
 * Возвращает объект значений или null при отмене.
 */
export function formDialog({ title, intro, fields, okText = 'Сохранить' }) {
  return openDialog((close) => {
    const inputs = {};
    const form = h('form', {
      class: 'dlg-body',
      onsubmit: (e) => {
        e.preventDefault();
        const values = {};
        for (const [name, el] of Object.entries(inputs)) values[name] = el.type === 'checkbox' ? el.checked : el.value;
        close(values);
      },
    },
    h('h2', null, title),
    intro && h('p', { class: 'dlg-text' }, intro),
    fields.map((f, i) => {
      let input;
      const common = { name: f.name, required: !!f.required, placeholder: f.placeholder ?? '', autofocus: i === 0 };
      if (f.type === 'checkbox') {
        input = h('input', { type: 'checkbox', name: f.name, checked: !!f.value });
        inputs[f.name] = input;
        return h('label', { class: 'field-check' }, input, h('span', null, f.label, f.hint && h('span', { class: 'field-hint' }, ' — ', f.hint)));
      }
      if (f.type === 'textarea') input = h('textarea', { ...common, rows: 4, value: f.value ?? '' });
      else if (f.type === 'select') {
        input = h('select', common, f.options.map((o) => h('option', { value: o.value, selected: o.value === f.value }, o.label)));
        if (f.onchange) input.addEventListener('change', () => f.onchange(input.value, inputs));
      } else input = h('input', { ...common, type: f.type ?? 'text', value: f.value ?? '', maxlength: f.maxlength });
      inputs[f.name] = input;
      return h('label', { class: 'field', hidden: !!f.hidden },
        h('span', { class: 'field-label' }, f.label, f.required ? h('i', { class: 'req' }, ' *') : null),
        input,
        f.hint && h('span', { class: 'field-hint' }, f.hint),
      );
    }),
    h('div', { class: 'dlg-actions' },
      h('button', { type: 'button', class: 'btn', onclick: () => close(null) }, 'Отмена'),
      h('button', { type: 'submit', class: 'btn primary' }, okText),
    ));
    return form;
  });
}
