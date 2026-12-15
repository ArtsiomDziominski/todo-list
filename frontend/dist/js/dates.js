// Даты дедлайнов — строки "ГГГГ-ММ-ДД" в локальном времени.

const DAY = 86_400_000;
const pad = (n) => String(n).padStart(2, '0');

export const toISO = (d) => `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
export const todayISO = () => toISO(new Date());

export function addDaysISO(days) {
  const d = new Date();
  d.setDate(d.getDate() + days);
  return toISO(d);
}

export function parseISO(s) {
  const [y, m, d] = s.split('-').map(Number);
  return new Date(y, m - 1, d);
}

/** Сколько дней от сегодня до даты: 0 — сегодня, -2 — два дня назад. */
export function daysFromToday(s) {
  const now = new Date();
  const today = new Date(now.getFullYear(), now.getMonth(), now.getDate());
  return Math.round((parseISO(s) - today) / DAY);
}

export function plural(n, one, few, many) {
  const a = Math.abs(n) % 100, b = a % 10;
  if (a > 10 && a < 20) return many;
  if (b === 1) return one;
  if (b >= 2 && b <= 4) return few;
  return many;
}

const fmtShort = new Intl.DateTimeFormat('ru-RU', { day: 'numeric', month: 'short' });
const fmtYear = new Intl.DateTimeFormat('ru-RU', { day: 'numeric', month: 'short', year: 'numeric' });
const fmtStamp = new Intl.DateTimeFormat('ru-RU', { day: 'numeric', month: 'short', year: 'numeric', hour: '2-digit', minute: '2-digit' });
const fmtWeekday = new Intl.DateTimeFormat('ru-RU', { weekday: 'short' });

export function formatDate(s) {
  const d = parseISO(s);
  const f = d.getFullYear() === new Date().getFullYear() ? fmtShort : fmtYear;
  return f.format(d).replace(' г.', '').replace(/\.$/, '');
}

export const formatWeekday = (s) => fmtWeekday.format(parseISO(s));

/** Время из Go (RFC 3339) → «15 дек. 2026 г., 09:30». */
export const formatStamp = (ts) => (ts ? fmtStamp.format(new Date(ts)) : '—');
