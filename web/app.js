'use strict';

/* ============================================================
   LabBorrow browser client
   - single-page vanilla JS, embedded by the Go server
   - talks only to the documented /api contract
   ============================================================ */

const TOKEN_KEY = 'labborrow.accessToken';
const MANAGER_ROLES = new Set(['EQUIPMENT_ADMIN', 'ADMIN']);

const STATE_LABELS = {
  PENDING: '待审批',
  APPROVED: '已通过',
  BORROWED: '使用中',
  RETURNED: '已归还',
  REJECTED: '已驳回',
  CANCELLED: '已取消',
};

const STATUS_LABELS = {
  AVAILABLE: '可借',
  MAINTENANCE: '维修中',
  RETIRED: '已报废',
};

const ROLE_LABELS = {
  STUDENT: '学生',
  EQUIPMENT_ADMIN: '设备管理员',
  ADMIN: '系统管理员',
};

const NAV_ITEMS = [
  {
    id: 'catalog',
    label: '设备目录',
    icon: 'grid',
    kicker: 'EQUIPMENT CATALOG',
    title: '设备目录',
    description: '浏览设备、核对可用数量，并为合适的时段提交借用申请。',
  },
  {
    id: 'my',
    label: '我的申请',
    icon: 'clipboard',
    kicker: 'MY REQUESTS',
    title: '我的申请',
    description: '跟踪每一笔借用申请，从提交、审批到领取与归还。',
  },
  {
    id: 'review',
    label: '审批中心',
    icon: 'checks',
    kicker: 'APPROVAL DESK',
    title: '审批中心',
    managerOnly: true,
    description: '集中处理待审批申请，并完成领取与归还确认。',
  },
  {
    id: 'manage',
    label: '设备管理',
    icon: 'toolbox',
    kicker: 'EQUIPMENT OPS',
    title: '设备管理',
    managerOnly: true,
    description: '维护设备档案、库存数量与运行状态。',
  },
];

const ICONS = {
  grid: '<rect x="4" y="4" width="6.5" height="6.5" rx="1.6"/><rect x="13.5" y="4" width="6.5" height="6.5" rx="1.6"/><rect x="4" y="13.5" width="6.5" height="6.5" rx="1.6"/><rect x="13.5" y="13.5" width="6.5" height="6.5" rx="1.6"/>',
  clipboard: '<path d="M9 5H7a2 2 0 0 0-2 2v12a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V7a2 2 0 0 0-2-2h-2"/><rect x="9" y="3" width="6" height="4" rx="1.3"/><path d="M8.5 11h7M8.5 15h4.5"/>',
  checks: '<path d="m3.5 12 4.2 4L16 7.5"/><path d="m12.5 15.5 1.7 1.7L22 8"/><path d="M3.5 19h9"/>',
  toolbox: '<path d="M4 8.5h16v10.2a1.3 1.3 0 0 1-1.3 1.3H5.3A1.3 1.3 0 0 1 4 18.7V8.5Z"/><path d="M9 8.5V6a1.5 1.5 0 0 1 1.5-1.5h3A1.5 1.5 0 0 1 15 6v2.5M4 13h16M10 13v2h4v-2"/>',
  search: '<circle cx="11" cy="11" r="6.5"/><path d="m16 16 4 4"/>',
  plus: '<path d="M12 5v14M5 12h14"/>',
  refresh: '<path d="M20 8.5V4l-2 2A8 8 0 1 0 20 14"/><path d="M20 4h-4.5"/>',
  calendar: '<rect x="3.5" y="5" width="17" height="15.5" rx="2"/><path d="M7.5 3v4M16.5 3v4M3.5 9.5h17M8 13h2M14 13h2M8 17h2M14 17h2"/>',
  filter: '<path d="M4 5h16l-6.2 7.1v5.3l-3.6 2v-7.3L4 5Z"/>',
  close: '<path d="m6 6 12 12M18 6 6 18"/>',
  check: '<path d="m5 12.5 4.2 4.2L19 7"/>',
  xcircle: '<circle cx="12" cy="12" r="8.5"/><path d="m9 9 6 6M15 9l-6 6"/>',
  alert: '<path d="M12 3.5 21 20H3L12 3.5Z"/><path d="M12 9v5M12 17.3v.2"/>',
  info: '<circle cx="12" cy="12" r="8.5"/><path d="M12 11v5M12 7.7v.2"/>',
  clock: '<circle cx="12" cy="12" r="8.5"/><path d="M12 7v5l3.2 2"/>',
  user: '<circle cx="12" cy="8" r="3.5"/><path d="M5 20c.8-3.5 3.4-5.5 7-5.5s6.2 2 7 5.5"/>',
  edit: '<path d="m14.8 5.2 4 4M4 20l1-4L16.8 4.2a1.4 1.4 0 0 1 2 0l1 1a1.4 1.4 0 0 1 0 2L8 19l-4 1Z"/>',
  arrowRight: '<path d="M5 12h14M13 6l6 6-6 6"/>',
  arrowLeft: '<path d="M19 12H5M11 6l-6 6 6 6"/>',
  chevronLeft: '<path d="m15 5-7 7 7 7"/>',
  chevronRight: '<path d="m9 5 7 7-7 7"/>',
  waveform: '<path d="M3 12h4l2.3-6 4.2 12 2.3-6H21"/>',
  flask: '<path d="M9 3.5h6M11 3.5v6.8l-5.2 8.6a1.7 1.7 0 0 0 1.4 2.6h9.6a1.7 1.7 0 0 0 1.4-2.6L13 10.3V3.5"/><path d="M8 15h8"/>',
  cube: '<path d="m12 3 7.5 4.3v9.4L12 21l-7.5-4.3V7.3L12 3Z"/><path d="m4.7 7.5 7.3 4.2 7.3-4.2M12 11.7V21"/>',
  gauge: '<path d="M5 18a8 8 0 1 1 14 0"/><path d="m12 13 3.5-3.5M7.5 18h9"/><circle cx="12" cy="13" r="1.3"/>',
  inbox: '<path d="M4 5.5h16v13H4z"/><path d="M4 14h4l1.5 2h5L16 14h4"/>',
  undo: '<path d="M9 8 4 12l5 4"/><path d="M4 12h9a6 6 0 0 1 6 6v1"/>',
  lock: '<rect x="5" y="10" width="14" height="10" rx="2.2"/><path d="M8.5 10V7.5a3.5 3.5 0 0 1 7 0V10"/>',
  file: '<path d="M6 3.5h7l5 5V20H6V3.5Z"/><path d="M13 3.5v5h5M9 13h6M9 16.5h4"/>',
};

const state = {
  token: '',
  user: null,
  view: 'catalog',
  renderSeq: 0,
  loginBusy: false,
  catalog: {
    page: 1,
    size: 9,
    keyword: '',
    status: '',
    windowOpen: false,
    windowStart: '',
    windowEnd: '',
    items: new Map(),
  },
  my: {
    page: 1,
    size: 10,
    filterState: '',
    items: new Map(),
  },
  admin: {
    page: 1,
    size: 10,
    filterState: 'PENDING',
    items: new Map(),
  },
  manage: {
    page: 1,
    size: 10,
    keyword: '',
    status: '',
    items: new Map(),
  },
};

let activeModal = null;
let authExpiryTimer = null;
let clockTimer = null;
let bootHidden = false;

const el = {};

/* ============================================================
   Small helpers
   ============================================================ */

function $(selector, root = document) {
  return root.querySelector(selector);
}

function icon(name, className = '') {
  const body = ICONS[name] || ICONS.info;
  return `<svg class="icon ${className}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${body}</svg>`;
}

function esc(value) {
  return String(value ?? '').replace(/[&<>"']/g, (character) => ({
    '&': '&amp;',
    '<': '&lt;',
    '>': '&gt;',
    '"': '&quot;',
    "'": '&#39;',
  })[character]);
}

function pad(value) {
  return String(value).padStart(2, '0');
}

function charLength(value) {
  return Array.from(String(value ?? '')).length;
}

function isManager() {
  return !!state.user && MANAGER_ROLES.has(state.user.role);
}

function roleLabel(role) {
  return ROLE_LABELS[role] || role || '—';
}

function stateLabel(value) {
  return STATE_LABELS[value] || value || '—';
}

function statusLabel(value) {
  return STATUS_LABELS[value] || value || '—';
}

function stateBadge(value, extraClass = '') {
  const key = String(value || '').toLowerCase();
  return `<span class="badge badge--${esc(key)} ${extraClass}">${esc(stateLabel(value))}</span>`;
}

function statusBadge(value) {
  const key = String(value || '').toLowerCase();
  return `<span class="badge badge--${esc(key)}">${esc(statusLabel(value))}</span>`;
}

function todayStamp() {
  const now = new Date();
  return `${now.getFullYear()}.${pad(now.getMonth() + 1)}.${pad(now.getDate())}`;
}

function clockStamp() {
  const now = new Date();
  return `${pad(now.getHours())}:${pad(now.getMinutes())}`;
}

function fmtDateTime(value) {
  if (!value) return '—';
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return '—';
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}`;
}

function fmtDate(value) {
  if (!value) return '—';
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return '—';
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}`;
}

function fmtDateShort(value) {
  if (!value) return '—';
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return '—';
  return `${pad(date.getMonth() + 1)}/${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}`;
}

function fmtTimeShort(value) {
  if (!value) return '—';
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return '—';
  return `${pad(date.getHours())}:${pad(date.getMinutes())}`;
}

function fmtWindow(start, end) {
  if (!start || !end) return '—';
  return `${fmtDateShort(start)} → ${fmtDateShort(end)}`;
}

function toLocalInput(value) {
  const date = value ? new Date(value) : new Date();
  if (Number.isNaN(date.getTime())) return '';
  const local = new Date(date.getTime() - date.getTimezoneOffset() * 60_000);
  return local.toISOString().slice(0, 16);
}

function defaultBorrowTimes() {
  const start = new Date();
  start.setSeconds(0, 0);
  start.setMinutes(0);
  start.setHours(start.getHours() + 1);
  const end = new Date(start.getTime() + 2 * 60 * 60 * 1000);
  return {
    start: toLocalInput(start.toISOString()),
    end: toLocalInput(end.toISOString()),
  };
}

function isTerminal(reqState) {
  return ['RETURNED', 'REJECTED', 'CANCELLED'].includes(reqState);
}

function newIdempotencyKey() {
  if (window.crypto && typeof window.crypto.randomUUID === 'function') {
    return window.crypto.randomUUID();
  }
  return `web-${Date.now()}-${Math.random().toString(36).slice(2)}-${Math.random().toString(36).slice(2)}`;
}

function option(value, label, selected) {
  return `<option value="${esc(value)}"${selected === value ? ' selected' : ''}>${esc(label)}</option>`;
}

function debounce(fn, delay = 280) {
  let timer = null;
  return (...args) => {
    clearTimeout(timer);
    timer = setTimeout(() => fn(...args), delay);
  };
}

function deviceIcon(item) {
  const text = `${item.name || ''} ${item.model || ''} ${item.category || ''}`.toLowerCase();
  if (text.includes('3d') || text.includes('打印')) return 'cube';
  if (text.includes('示波') || text.includes('信号') || text.includes('波')) return 'waveform';
  if (text.includes('万用') || text.includes('表') || text.includes('电源')) return 'gauge';
  return 'flask';
}

function deviceTone(item) {
  if (item.status === 'RETIRED') return 'grey';
  const text = `${item.name || ''} ${item.category || ''}`;
  if (text.includes('打印') || text.includes('制造')) return 'blue';
  if (text.includes('万用') || text.includes('电源')) return 'sand';
  if (Number(item.id) % 3 === 0) return 'sand';
  return '';
}

function badgeClassTone(tone) {
  return tone ? ` equipment-glyph--${tone}` : '';
}

function initials(name) {
  const cleaned = String(name || '?').replace(/[^a-zA-Z0-9]/g, '');
  return (cleaned.slice(0, 2) || '?').toUpperCase();
}

function errorMeta(error) {
  if (error instanceof ApiError) {
    return [error.code, error.traceId].filter(Boolean).join(' · ');
  }
  return '';
}

function errorStateHTML(error) {
  const message = error instanceof Error ? error.message : String(error || '发生了未知错误');
  const code = errorMeta(error);
  return `
    <div class="error-state">
      <span class="error-icon">${icon('alert')}</span>
      <h3>暂时无法加载</h3>
      <p>${esc(message)}</p>
      ${code ? `<span class="error-code">${esc(code)}</span>` : ''}
      <button class="button button--secondary" type="button" data-action="retry-view">${icon('refresh')} 重新加载</button>
    </div>`;
}

/* ============================================================
   API client
   ============================================================ */

class ApiError extends Error {
  constructor(message, code, traceId = null, status = 0) {
    super(message);
    this.name = 'ApiError';
    this.code = code;
    this.traceId = traceId;
    this.status = status;
  }
}

async function apiRequest(path, options = {}) {
  const {
    method = 'GET',
    body,
    idempotencyKey,
    auth = true,
  } = options;

  const headers = { Accept: 'application/json' };
  if (auth && state.token) {
    headers.Authorization = `Bearer ${state.token}`;
  }
  if (body !== undefined) {
    headers['Content-Type'] = 'application/json';
  }
  if (idempotencyKey) {
    headers['Idempotency-Key'] = idempotencyKey;
  }

  let response;
  try {
    response = await fetch(`/api${path}`, {
      method,
      headers,
      body: body === undefined ? undefined : JSON.stringify(body),
    });
  } catch (error) {
    throw new ApiError('无法连接服务器，请确认服务正在运行。', 'NETWORK_ERROR');
  }

  let payload = null;
  const raw = await response.text();
  if (raw) {
    try {
      payload = JSON.parse(raw);
    } catch (error) {
      payload = null;
    }
  }

  if (!response.ok || !payload || payload.code !== 'OK') {
    if (response.status === 401 && auth && state.token) {
      handleSessionExpired();
    }
    const apiError = new ApiError(
      payload?.message || `请求失败（HTTP ${response.status}）`,
      payload?.code || `HTTP_${response.status}`,
      payload?.traceId || null,
      response.status,
    );
    console.warn('[LabBorrow API]', method, path, apiError.status, apiError.code, apiError.traceId);
    throw apiError;
  }

  return payload.data;
}

/* ============================================================
   Toast / errors
   ============================================================ */

function toast(message, options = {}) {
  const {
    type = 'success',
    title = type === 'error' ? '操作未完成' : type === 'info' ? '提示' : '操作成功',
    meta = '',
    timeout = 4200,
  } = options;

  const root = el.toastRoot;
  if (!root) return;
  while (root.children.length >= 4) {
    root.firstElementChild?.remove();
  }

  const node = document.createElement('div');
  node.className = `toast toast--${type}`;
  node.setAttribute('role', type === 'error' ? 'alert' : 'status');
  node.innerHTML = `
    <span class="toast-icon">${icon(type === 'error' ? 'alert' : type === 'info' ? 'info' : 'check')}</span>
    <span class="toast-copy">
      <strong>${esc(title)}</strong>
      <span>${esc(message)}${meta ? ` <span class="toast-meta">${esc(meta)}</span>` : ''}</span>
    </span>
    <button class="toast-close" type="button" aria-label="关闭通知">${icon('close')}</button>`;
  root.appendChild(node);

  let removed = false;
  const remove = () => {
    if (removed) return;
    removed = true;
    node.classList.add('is-leaving');
    setTimeout(() => node.remove(), 220);
  };
  node.querySelector('.toast-close').addEventListener('click', remove);
  setTimeout(remove, timeout);
}

function notifyError(error) {
  if (!error) return;
  if (!(error instanceof ApiError) && !(error instanceof Error)) {
    toast(String(error), { type: 'error' });
    return;
  }
  toast(error.message || '操作失败，请稍后重试。', {
    type: 'error',
    meta: errorMeta(error),
  });
}

/* ============================================================
   Session / login
   ============================================================ */

function decodeToken(token) {
  try {
    const parts = String(token).split('.');
    if (parts.length !== 3) return null;
    const base64 = parts[1].replace(/-/g, '+').replace(/_/g, '/');
    const padded = base64.padEnd(Math.ceil(base64.length / 4) * 4, '=');
    const binary = atob(padded);
    const bytes = Uint8Array.from(binary, (char) => char.charCodeAt(0));
    const claims = JSON.parse(new TextDecoder().decode(bytes));
    if (!claims || !claims.sub || !claims.role || !claims.exp) return null;
    return {
      id: Number(claims.sub),
      username: String(claims.username || ''),
      role: String(claims.role),
      expiresAt: Number(claims.exp) * 1000,
    };
  } catch (error) {
    return null;
  }
}

function setLoginError(message = '') {
  if (!el.loginError) return;
  el.loginError.textContent = message;
  el.loginError.hidden = !message;
}

function setLoginBusy(busy) {
  state.loginBusy = busy;
  if (!el.loginSubmit) return;
  el.loginSubmit.disabled = busy;
  el.loginSubmit.classList.toggle('is-loading', busy);
  el.loginSubmit.querySelector('.button-label').textContent = busy ? '正在登录…' : '进入工作台';
}

async function handleLogin(event) {
  event.preventDefault();
  if (state.loginBusy) return;

  const username = el.loginUsername?.value ?? '';
  const password = el.loginPassword?.value ?? '';
  setLoginError('');
  if (!username.trim() || !password) {
    setLoginError('请输入用户名和密码。');
    return;
  }

  setLoginBusy(true);
  try {
    const data = await apiRequest('/auth/login', {
      method: 'POST',
      auth: false,
      body: { username, password },
    });
    const user = decodeToken(data?.accessToken);
    if (!user) {
      throw new Error('登录凭证异常，请重试。');
    }
    if (user.expiresAt <= Date.now() + 1000) {
      throw new Error('登录凭证已过期，请重试。');
    }
    state.token = data.accessToken;
    state.user = user;
    sessionStorage.setItem(TOKEN_KEY, state.token);
    if (el.loginPassword) el.loginPassword.value = '';
    enterApp();
  } catch (error) {
    setLoginError(
      error instanceof ApiError
        ? `${error.message}${error.code ? `（${error.code}）` : ''}`
        : error.message || '登录失败，请稍后重试。',
    );
  } finally {
    setLoginBusy(false);
  }
}

function clearSession() {
  state.token = '';
  state.user = null;
  sessionStorage.removeItem(TOKEN_KEY);
  clearTimeout(authExpiryTimer);
  authExpiryTimer = null;
  clearInterval(clockTimer);
  clockTimer = null;
}

function clearToasts() {
  if (el.toastRoot) el.toastRoot.replaceChildren();
}

function showLogin(message = '') {
  closeModal();
  clearToasts();
  clearInterval(clockTimer);
  clockTimer = null;
  if (el.workspace) el.workspace.hidden = true;
  if (el.loginView) el.loginView.hidden = false;
  if (el.body) el.body.classList.remove('modal-open');
  window.scrollTo({ top: 0, behavior: 'auto' });
  setLoginBusy(false);
  setLoginError(message);
  if (el.loginPassword) el.loginPassword.value = '';
  document.title = '登录 · LabBorrow';
  document.querySelectorAll('.demo-account').forEach((button) => button.classList.remove('is-selected'));
  hideBoot();
  setTimeout(() => el.loginUsername?.focus(), 80);
}

function handleSessionExpired() {
  if (!state.token) return;
  clearSession();
  showLogin('登录状态已过期，请重新登录。');
}

function logout() {
  if (!state.token) {
    showLogin('');
    return;
  }
  clearSession();
  showLogin('');
}

function scheduleExpiry() {
  clearTimeout(authExpiryTimer);
  if (!state.user?.expiresAt) return;
  const delay = Math.max(0, state.user.expiresAt - Date.now() + 1000);
  authExpiryTimer = setTimeout(() => {
    clearSession();
    showLogin('登录状态已过期，请重新登录。');
  }, delay);
}

function enterApp() {
  closeModal();
  clearToasts();
  setLoginError('');
  if (el.loginView) el.loginView.hidden = true;
  if (el.workspace) el.workspace.hidden = false;
  updateUserChrome();
  renderNav();
  startClock();
  scheduleExpiry();
  hideBoot();
  navigate('catalog');
}

function updateUserChrome() {
  const user = state.user;
  if (!user) return;
  const name = user.username || '用户';
  if (el.userName) el.userName.textContent = name;
  if (el.userRole) el.userRole.textContent = `${roleLabel(user.role)} · ${user.role}`;
  if (el.userAvatar) el.userAvatar.textContent = initials(name);
  if (el.topRoleBadge) {
    el.topRoleBadge.textContent = user.role;
    el.topRoleBadge.title = roleLabel(user.role);
  }
}

function startClock() {
  updateClock();
  clearInterval(clockTimer);
  clockTimer = setInterval(updateClock, 30_000);
}

function updateClock() {
  if (el.clockDate) el.clockDate.textContent = todayStamp();
  if (el.clockTime) el.clockTime.textContent = clockStamp();
}

function hideBoot() {
  if (bootHidden || !el.bootScreen) return;
  bootHidden = true;
  requestAnimationFrame(() => {
    el.bootScreen.classList.add('is-leaving');
    setTimeout(() => {
      el.bootScreen.hidden = true;
    }, 380);
  });
}

function restoreSession() {
  const token = sessionStorage.getItem(TOKEN_KEY);
  if (!token) {
    showLogin('');
    return;
  }
  const user = decodeToken(token);
  if (!user || user.expiresAt <= Date.now() + 1000) {
    clearSession();
    showLogin('登录状态已过期，请重新登录。');
    return;
  }
  state.token = token;
  state.user = user;
  enterApp();
}

/* ============================================================
   Navigation / page metadata
   ============================================================ */

function allowedNavItems() {
  return NAV_ITEMS.filter((item) => !item.managerOnly || isManager());
}

function renderNav() {
  if (!el.mainNav) return;
  el.mainNav.innerHTML = allowedNavItems().map((item) => `
    <button type="button" class="nav-item" data-view="${item.id}">
      <span class="nav-icon">${icon(item.icon)}</span>
      <span>${esc(item.label)}</span>
    </button>`).join('');
  setActiveNav(state.view);
}

function setActiveNav(view) {
  if (!el.mainNav) return;
  el.mainNav.querySelectorAll('[data-view]').forEach((button) => {
    const active = button.dataset.view === view;
    button.classList.toggle('is-active', active);
    if (active) button.setAttribute('aria-current', 'page');
    else button.removeAttribute('aria-current');
  });
}

function setPageMeta(view) {
  const meta = NAV_ITEMS.find((item) => item.id === view) || NAV_ITEMS[0];
  if (el.pageKicker) el.pageKicker.textContent = meta.kicker;
  if (el.pageTitle) el.pageTitle.textContent = meta.title;
  document.title = `${meta.title} · LabBorrow`;
}

function navigate(view) {
  const meta = NAV_ITEMS.find((item) => item.id === view);
  if (!meta || (meta.managerOnly && !isManager())) {
    view = 'catalog';
  }
  state.view = view;
  setActiveNav(view);
  setPageMeta(view);
  window.scrollTo({ top: 0, behavior: 'auto' });
  reloadCurrentView();
}

async function reloadCurrentView() {
  if (!state.token || !state.user) return;
  const seq = ++state.renderSeq;
  try {
    if (state.view === 'catalog') {
      await loadCatalog(seq);
    } else if (state.view === 'my') {
      await loadMyRequests(seq);
    } else if (state.view === 'review') {
      if (!isManager()) {
        navigate('catalog');
        return;
      }
      await loadReviewRequests(seq);
    } else if (state.view === 'manage') {
      if (!isManager()) {
        navigate('catalog');
        return;
      }
      await loadManageEquipments(seq);
    }
  } catch (error) {
    if (seq !== state.renderSeq || !state.token) return;
    console.error(error);
    el.viewContainer.innerHTML = `<section class="view">${errorStateHTML(error)}</section>`;
  }
}

function leadHTML(description, metaHTML = '') {
  return `
    <div class="view-lead">
      <p>${esc(description)}</p>
      <span class="lead-rule"></span>
      <span class="view-lead-meta">${metaHTML}</span>
    </div>`;
}

/* ============================================================
   Loading placeholders
   ============================================================ */

function equipmentGridSkeleton(count = 6) {
  return `<div class="skeleton-grid">${Array.from({ length: count }, () => `
    <div class="skeleton-card">
      <div class="skeleton sk-icon"></div>
      <div class="skeleton sk-line sk-line--title"></div>
      <div class="skeleton sk-line sk-line--short"></div>
      <div class="skeleton sk-line sk-line--medium"></div>
      <div class="skeleton sk-line sk-line--meter"></div>
      <div class="skeleton sk-line sk-line--button"></div>
    </div>`).join('')}</div>`;
}

function requestListSkeleton(count = 3) {
  return `<div class="skeleton-list">${Array.from({ length: count }, () => `
    <div class="skeleton-row">
      <div class="skeleton sk-icon"></div>
      <div class="sk-copy">
        <div class="skeleton sk-line sk-line--title"></div>
        <div class="skeleton sk-line sk-line--medium"></div>
        <div class="skeleton sk-line sk-line--short"></div>
      </div>
    </div>`).join('')}</div>`;
}

function manageListSkeleton(count = 4) {
  return `<div class="skeleton-list">${Array.from({ length: count }, () => `
    <div class="skeleton-row">
      <div class="skeleton sk-icon"></div>
      <div class="sk-copy">
        <div class="skeleton sk-line sk-line--title"></div>
        <div class="skeleton sk-line sk-line--short"></div>
      </div>
    </div>`).join('')}</div>`;
}

function pagerHTML(total, page, size, action) {
  const pages = Math.max(1, Math.ceil(total / size));
  if (!total) return '';
  if (pages <= 1) {
    return `<div class="pager"><span class="pager-info">第 1 / 1 页 · 共 ${total} 条</span></div>`;
  }

  const buttons = [];
  const addButton = (value, label, disabled = false, current = false) => {
    if (current) {
      buttons.push(`<span class="pager-button is-current" aria-current="page">${label}</span>`);
      return;
    }
    buttons.push(`<button type="button" class="pager-button" data-action="${action}" data-page="${value}"${disabled ? ' disabled' : ''}>${label}</button>`);
  };

  addButton(page - 1, icon('chevronLeft'), page <= 1);

  const windowPages = new Set([1, pages, page - 1, page, page + 1]);
  if (page <= 3) [2, 3, 4].forEach((value) => value < pages && windowPages.add(value));
  if (page >= pages - 2) [pages - 3, pages - 2, pages - 1].forEach((value) => value > 1 && windowPages.add(value));
  const sorted = [...windowPages].filter((value) => value >= 1 && value <= pages).sort((a, b) => a - b);
  let last = 0;
  for (const value of sorted) {
    if (last && value - last > 1) {
      buttons.push('<span class="pager-button" aria-hidden="true">…</span>');
    }
    addButton(value, value, false, value === page);
    last = value;
  }

  addButton(page + 1, icon('chevronRight'), page >= pages);
  return `<div class="pager" role="navigation" aria-label="分页">${buttons.join('')}<span class="pager-info">共 ${total} 条</span></div>`;
}

function emptyStateHTML({ iconName = 'inbox', title, description, action = '' }) {
  return `
    <div class="empty-state">
      <span class="empty-icon">${icon(iconName)}</span>
      <h3>${esc(title)}</h3>
      <p>${esc(description)}</p>
      ${action}
    </div>`;
}

/* ============================================================
   Equipment catalog
   ============================================================ */

async function loadCatalog(seq) {
  const meta = NAV_ITEMS.find((item) => item.id === 'catalog');
  const c = state.catalog;
  const activeWindow = Boolean(c.windowStart && c.windowEnd);
  const defaults = defaultBorrowTimes();
  const startValue = c.windowStart ? toLocalInput(c.windowStart) : defaults.start;
  const endValue = c.windowEnd ? toLocalInput(c.windowEnd) : defaults.end;
  const activeWindowText = activeWindow ? fmtWindow(c.windowStart, c.windowEnd) : '';

  el.viewContainer.innerHTML = `
    <section class="view">
      ${leadHTML(meta.description, `${icon('clock')} ${activeWindow ? '时段可用量' : '当前可用量'}`)}
      <form id="catalog-search-form" class="toolbar" novalidate>
        <div class="toolbar-search">
          <span class="search-icon">${icon('search')}</span>
          <input id="catalog-keyword" name="keyword" type="search" maxlength="64" autocomplete="off" placeholder="搜索设备名称或型号…" value="${esc(c.keyword)}">
        </div>
        <div class="select-wrap">
          <select data-filter="catalog-status" aria-label="按设备状态筛选">
            ${option('', '全部状态', c.status)}
            ${option('AVAILABLE', '可借', c.status)}
            ${option('MAINTENANCE', '维修中', c.status)}
            ${option('RETIRED', '已报废', c.status)}
          </select>
        </div>
        <span class="toolbar-divider"></span>
        <button class="filter-button ${c.windowOpen || activeWindow ? 'is-active' : ''}" type="button" data-action="toggle-catalog-time" aria-expanded="${c.windowOpen}">
          ${icon('calendar')}<span>时间段</span>
        </button>
        <span class="toolbar-spacer"></span>
        <button class="button button--secondary" type="submit">查询</button>
        <button class="icon-only-button" type="button" data-action="refresh-catalog" title="刷新设备">${icon('refresh')}</button>
      </form>
      <div id="catalog-time-filter" class="time-filter" ${c.windowOpen ? '' : 'hidden'}>
        <label class="field">
          <span class="field-label">开始时间</span>
          <input id="catalog-start" type="datetime-local" step="60" value="${esc(startValue)}">
        </label>
        <label class="field">
          <span class="field-label">结束时间</span>
          <input id="catalog-end" type="datetime-local" step="60" value="${esc(endValue)}">
        </label>
        <button class="button button--primary" type="button" data-action="apply-catalog-time">按此时段查询</button>
        ${activeWindow ? `<button class="button button--ghost" type="button" data-action="clear-catalog-time">清除时段</button>` : ''}
        <span class="field-hint">时间区间为左闭右开，首尾相接不算冲突。</span>
      </div>
      <div class="results-head">
        <span id="catalog-summary">正在读取设备…</span>
        <span class="filter-summary">
          ${icon('clock')}
          <span>${activeWindow ? `按 <strong>${esc(activeWindowText)}</strong> 计算可用量` : '按当前时刻计算可用量'}</span>
        </span>
      </div>
      <div id="catalog-results">${equipmentGridSkeleton(6)}</div>
    </section>`;

  const params = new URLSearchParams();
  params.set('page', c.page);
  params.set('size', c.size);
  if (c.keyword) params.set('keyword', c.keyword);
  if (c.status) params.set('status', c.status);
  if (activeWindow) {
    params.set('startTime', c.windowStart);
    params.set('endTime', c.windowEnd);
  }

  let data;
  try {
    data = await apiRequest(`/equipments?${params.toString()}`);
  } catch (error) {
    if (seq !== state.renderSeq || !state.token) return;
    const summary = document.getElementById('catalog-summary');
    if (summary) summary.textContent = '设备读取失败';
    const results = document.getElementById('catalog-results');
    if (results) results.innerHTML = errorStateHTML(error);
    return;
  }
  if (seq !== state.renderSeq || !state.token) return;

  c.items = new Map((data.list || []).map((item) => [Number(item.id), item]));
  const total = Number(data.total || 0);
  if (data.page && Number(data.page) !== c.page) c.page = Number(data.page);
  const summary = document.getElementById('catalog-summary');
  if (summary) {
    summary.innerHTML = `共 <strong>${total}</strong> 台设备${activeWindow ? ' · 已按时段筛选' : ''}`;
  }

  const results = document.getElementById('catalog-results');
  if (!results) return;
  if (!(data.list || []).length) {
    results.innerHTML = emptyStateHTML({
      iconName: 'search',
      title: '没有找到匹配的设备',
      description: c.keyword || c.status || activeWindow
        ? '试试更换关键词、状态或借用时段。'
        : '设备目录还是空的，管理员新增设备后会显示在这里。',
      action: (c.keyword || c.status || activeWindow)
        ? '<button class="button button--secondary" type="button" data-action="clear-catalog-filters">清除筛选</button>'
        : '',
    });
    return;
  }

  results.innerHTML = `
    <div class="equipment-grid">
      ${(data.list || []).map((item) => equipmentCardHTML(item)).join('')}
    </div>
    ${pagerHTML(total, c.page, Number(data.size || c.size), 'catalog-page')}`;
}

function equipmentCardHTML(item) {
  const available = Number(item.availableQuantity || 0);
  const total = Number(item.totalQuantity || 0);
  const percent = total > 0 ? Math.max(0, Math.min(100, Math.round((available / total) * 100))) : 0;
  const isAvailable = item.status === 'AVAILABLE';
  const canRequest = isAvailable && available > 0;
  const tone = deviceTone(item);
  const meterTone = item.status === 'MAINTENANCE' || item.status === 'RETIRED'
    ? ' availability-meter--maintenance'
    : available <= 0
      ? ' availability-meter--empty'
      : '';
  let actionLabel = '申请借用';
  if (!isAvailable) {
    actionLabel = item.status === 'RETIRED' ? '已报废' : '维修中';
  } else if (available <= 0) {
    actionLabel = '该时段约满';
  }

  return `
    <article class="equipment-card${canRequest ? '' : ' is-unavailable'}">
      <div class="equipment-card-top">
        <span class="equipment-glyph${badgeClassTone(tone)}">${icon(deviceIcon(item))}</span>
        ${statusBadge(item.status)}
      </div>
      <h3 title="${esc(item.name)}">${esc(item.name)}</h3>
      <p class="equipment-model">${esc(item.model || '—')}</p>
      <div class="equipment-tags">
        <span class="tag">${esc(item.category || '未分类')}</span>
        <span class="equipment-id">ID ${esc(item.id)}</span>
      </div>
      <div class="availability">
        <div class="availability-head">
          <span class="availability-count"><strong>${available}</strong> <span>/ ${total} 台可用</span></span>
          <span class="availability-label">${state.catalog.windowStart ? '所选时段' : '当前时刻'}</span>
        </div>
        <div class="availability-meter${meterTone}"><i style="width: ${percent}%"></i></div>
      </div>
      <p class="equipment-remark${item.remark ? '' : ' is-empty'}" title="${esc(item.remark || '')}">${esc(item.remark || '暂无位置备注')}</p>
      <div class="equipment-actions">
        <button class="button ${canRequest ? 'button--primary' : 'button--secondary'}" type="button"
          data-action="borrow" data-id="${Number(item.id)}" ${canRequest ? '' : 'disabled'}>
          ${canRequest ? icon('arrowRight') : icon('lock')} ${esc(actionLabel)}
        </button>
        ${isManager() ? `<button class="icon-only-button" type="button" data-action="edit-equipment" data-id="${Number(item.id)}" title="编辑设备">${icon('edit')}</button>` : ''}
      </div>
    </article>`;
}

/* ============================================================
   Request rendering
   ============================================================ */

function requestCardHTML(req, mode) {
  const isSelf = Number(req.userId) === Number(state.user?.id);
  const overdue = req.overdue
    ? `<span class="badge badge--overdue">逾期 ${Number(req.overdueDays || 0)} 天</span>`
    : '';
  const applicantMeta = mode === 'admin'
    ? `<div class="request-meta"><span>申请人</span><strong>${esc(req.username)}</strong><small>UID ${esc(req.userId)}</small></div>`
    : `<div class="request-meta"><span>数量</span><strong>${esc(req.quantity)} 台</strong><small>共 ${esc(req.quantity)} 件设备</small></div>`;
  const thirdMeta = mode === 'admin'
    ? `<div class="request-meta"><span>数量</span><strong>${esc(req.quantity)} 台</strong><small>申请数量</small></div>`
    : `<div class="request-meta"><span>审批人</span><strong>${esc(req.reviewerName || '尚未审批')}</strong><small>${req.reviewTime ? esc(fmtDateShort(req.reviewTime)) : '—'}</small></div>`;
  const lastMeta = mode === 'admin'
    ? `<div class="request-meta"><span>审批</span><strong>${esc(req.reviewerName || '待处理')}</strong><small>${req.reviewTime ? esc(fmtDateShort(req.reviewTime)) : '—'}</small></div>`
    : `<div class="request-meta"><span>提交时间</span><strong>${esc(fmtDateShort(req.createdAt))}</strong><small>REQ-${String(req.id).padStart(6, '0')}</small></div>`;

  const notes = [];
  if (req.state === 'REJECTED' && req.rejectReason) {
    notes.push(`<div class="request-note request-note--danger">${icon('xcircle')}<span><strong>驳回理由</strong> · ${esc(req.rejectReason)}</span></div>`);
  }
  if (req.overdue) {
    notes.push(`<div class="request-note request-note--danger">${icon('alert')}<span>该申请已逾期 ${Number(req.overdueDays || 0)} 天${req.state === 'BORROWED' ? '，请尽快归还设备。' : '，逾期记录已保留。'}</span></div>`);
  } else if (req.state === 'BORROWED' && req.pickupTime) {
    notes.push(`<div class="request-note">${icon('clock')}<span>已于 ${esc(fmtDateTime(req.pickupTime))} 领取设备。</span></div>`);
  } else if (req.state === 'RETURNED' && req.returnTime) {
    notes.push(`<div class="request-note">${icon('check')}<span>已于 ${esc(fmtDateTime(req.returnTime))} 完成归还，名额已释放。</span></div>`);
  }

  let actions = '';
  if (mode === 'my') {
    if (req.state === 'PENDING' || req.state === 'APPROVED') {
      actions = `<button class="button button--secondary" type="button" data-action="cancel-request" data-id="${Number(req.id)}">${icon('xcircle')} 取消申请</button>`;
    } else {
      actions = '<span class="request-empty-action">流程已结束</span>';
    }
  } else if (mode === 'admin') {
    if (req.state === 'PENDING') {
      actions = isSelf
        ? `<button class="button button--secondary" type="button" disabled title="不能审批本人申请">${icon('lock')} 本人申请</button>`
        : `<button class="button button--primary" type="button" data-action="review-request" data-id="${Number(req.id)}">${icon('check')} 审批</button>`;
    } else if (req.state === 'APPROVED') {
      actions = `<button class="button button--primary" type="button" data-action="pickup-request" data-id="${Number(req.id)}">${icon('inbox')} 确认领取</button>`;
    } else if (req.state === 'BORROWED') {
      actions = `<button class="button button--secondary" type="button" data-action="return-request" data-id="${Number(req.id)}">${icon('undo')} 确认归还</button>`;
    } else {
      actions = '<span class="request-empty-action">流程已结束</span>';
    }
  }

  return `
    <article class="request-card">
      <div class="request-primary">
        <div class="request-topline">
          <span class="request-id">REQ-${String(req.id).padStart(6, '0')}</span>
          ${stateBadge(req.state)}
          ${overdue}
          ${isSelf && mode === 'admin' ? `<span class="self-flag">${icon('user')} 本人申请</span>` : ''}
        </div>
        <h3>${esc(req.equipmentName)}<span class="model">${esc(req.equipmentModel)}</span></h3>
        <p class="request-purpose">用途 · ${esc(req.purpose)}</p>
        <div class="request-meta-grid">
          <div class="request-meta"><span>借用时段</span><strong>${esc(fmtDateShort(req.startTime))}</strong><small>→ ${esc(fmtDateShort(req.endTime))}</small></div>
          ${applicantMeta}
          ${thirdMeta}
          ${lastMeta}
        </div>
        ${notes.join('')}
      </div>
      <aside class="request-side">
        <div class="request-created">创建于<br>${esc(fmtDateTime(req.createdAt))}</div>
        <div class="request-actions">${actions}</div>
      </aside>
    </article>`;
}

function requestListHTML(items, mode) {
  return `<div class="request-list">${items.map((item) => requestCardHTML(item, mode)).join('')}</div>`;
}

/* ============================================================
   My requests
   ============================================================ */

async function loadMyRequests(seq) {
  const meta = NAV_ITEMS.find((item) => item.id === 'my');
  const mine = state.my;
  el.viewContainer.innerHTML = `
    <section class="view">
      ${leadHTML(meta.description, `${icon('file')} 仅显示当前账号`)}
      <div class="toolbar">
        <div class="select-wrap">
          <select data-filter="my-state" aria-label="按状态筛选我的申请">
            ${option('', '全部状态', mine.filterState)}
            ${Object.entries(STATE_LABELS).map(([value, label]) => option(value, label, mine.filterState)).join('')}
          </select>
        </div>
        <span class="toolbar-spacer"></span>
        <button class="icon-only-button" type="button" data-action="refresh-my" title="刷新">${icon('refresh')}</button>
      </div>
      <div class="results-head">
        <span id="my-summary">正在读取申请…</span>
        <span class="filter-summary">${icon('clock')} 按提交时间倒序</span>
      </div>
      <div id="my-results">${requestListSkeleton(3)}</div>
    </section>`;

  const params = new URLSearchParams({ page: mine.page, size: mine.size });
  if (mine.filterState) params.set('state', mine.filterState);

  let data;
  try {
    data = await apiRequest(`/borrow-requests/me?${params.toString()}`);
  } catch (error) {
    if (seq !== state.renderSeq || !state.token) return;
    const summary = document.getElementById('my-summary');
    if (summary) summary.textContent = '申请读取失败';
    const results = document.getElementById('my-results');
    if (results) results.innerHTML = errorStateHTML(error);
    return;
  }
  if (seq !== state.renderSeq || !state.token) return;

  const items = data.list || [];
  mine.items = new Map(items.map((item) => [Number(item.id), item]));
  if (data.page && Number(data.page) !== mine.page) mine.page = Number(data.page);
  const total = Number(data.total || 0);
  const summary = document.getElementById('my-summary');
  if (summary) summary.innerHTML = `共 <strong>${total}</strong> 条申请`;
  const results = document.getElementById('my-results');
  if (!results) return;

  if (!items.length) {
    results.innerHTML = emptyStateHTML({
      iconName: 'clipboard',
      title: mine.filterState ? '当前状态下没有申请' : '还没有借用申请',
      description: mine.filterState
        ? '切换状态看看其他申请，或回到设备目录发起新的借用。'
        : '从设备目录选择一台可用设备，提交你的第一条借用申请。',
      action: '<button class="button button--primary" type="button" data-action="go-catalog">去设备目录</button>',
    });
    return;
  }
  results.innerHTML = `${requestListHTML(items, 'my')}${pagerHTML(total, mine.page, Number(data.size || mine.size), 'my-page')}`;
}

/* ============================================================
   Approval center
   ============================================================ */

async function loadReviewRequests(seq) {
  const meta = NAV_ITEMS.find((item) => item.id === 'review');
  const admin = state.admin;
  el.viewContainer.innerHTML = `
    <section class="view">
      ${leadHTML(meta.description, `${icon('checks')} 审批队列`)}
      <div class="toolbar">
        <div class="select-wrap">
          <select data-filter="admin-state" aria-label="按状态筛选申请">
            ${option('', '全部状态', admin.filterState)}
            ${Object.entries(STATE_LABELS).map(([value, label]) => option(value, label, admin.filterState)).join('')}
          </select>
        </div>
        <span class="toolbar-spacer"></span>
        <span class="filter-summary">${icon('info')} 本人申请不可自行审批</span>
        <button class="icon-only-button" type="button" data-action="refresh-admin" title="刷新">${icon('refresh')}</button>
      </div>
      <div class="results-head">
        <span id="admin-summary">正在读取申请…</span>
        <span class="filter-summary">${icon('clock')} 按提交时间倒序</span>
      </div>
      <div id="admin-results">${requestListSkeleton(3)}</div>
    </section>`;

  const params = new URLSearchParams({ page: admin.page, size: admin.size });
  if (admin.filterState) params.set('state', admin.filterState);

  let data;
  try {
    data = await apiRequest(`/borrow-requests?${params.toString()}`);
  } catch (error) {
    if (seq !== state.renderSeq || !state.token) return;
    const summary = document.getElementById('admin-summary');
    if (summary) summary.textContent = '申请读取失败';
    const results = document.getElementById('admin-results');
    if (results) results.innerHTML = errorStateHTML(error);
    return;
  }
  if (seq !== state.renderSeq || !state.token) return;

  const items = data.list || [];
  admin.items = new Map(items.map((item) => [Number(item.id), item]));
  if (data.page && Number(data.page) !== admin.page) admin.page = Number(data.page);
  const total = Number(data.total || 0);
  const summary = document.getElementById('admin-summary');
  if (summary) summary.innerHTML = `共 <strong>${total}</strong> 条申请${admin.filterState ? ` · ${stateLabel(admin.filterState)}` : ''}`;
  const results = document.getElementById('admin-results');
  if (!results) return;

  if (!items.length) {
    results.innerHTML = emptyStateHTML({
      iconName: 'checks',
      title: admin.filterState === 'PENDING' ? '当前没有待审批申请' : '当前筛选下没有申请',
      description: admin.filterState === 'PENDING'
        ? '审批队列已清空，新的借用申请会出现在这里。'
        : '试试切换状态，或等待新的借用申请。',
    });
    return;
  }
  results.innerHTML = `${requestListHTML(items, 'admin')}${pagerHTML(total, admin.page, Number(data.size || admin.size), 'admin-page')}`;
}

/* ============================================================
   Equipment management
   ============================================================ */

async function loadManageEquipments(seq) {
  const meta = NAV_ITEMS.find((item) => item.id === 'manage');
  const manage = state.manage;
  el.viewContainer.innerHTML = `
    <section class="view">
      ${leadHTML(meta.description, `${icon('toolbox')} 设备档案与库存`)}
      <form id="manage-search-form" class="toolbar" novalidate>
        <div class="toolbar-search">
          <span class="search-icon">${icon('search')}</span>
          <input id="manage-keyword" name="keyword" type="search" maxlength="64" autocomplete="off" placeholder="搜索设备名称或型号…" value="${esc(manage.keyword)}">
        </div>
        <div class="select-wrap">
          <select data-filter="manage-status" aria-label="按设备状态筛选">
            ${option('', '全部状态', manage.status)}
            ${option('AVAILABLE', '可借', manage.status)}
            ${option('MAINTENANCE', '维修中', manage.status)}
            ${option('RETIRED', '已报废', manage.status)}
          </select>
        </div>
        <span class="toolbar-divider"></span>
        <button class="button button--secondary" type="submit">查询</button>
        <span class="toolbar-spacer"></span>
        <button class="button button--primary" type="button" data-action="new-equipment">${icon('plus')} 新增设备</button>
        <button class="icon-only-button" type="button" data-action="refresh-manage" title="刷新">${icon('refresh')}</button>
      </form>
      <div class="results-head">
        <span id="manage-summary">正在读取设备…</span>
        <span class="filter-summary">${icon('info')} 维修或报废需满足库存与申请约束</span>
      </div>
      <div id="manage-results">${manageListSkeleton(4)}</div>
    </section>`;

  const params = new URLSearchParams({ page: manage.page, size: manage.size });
  if (manage.keyword) params.set('keyword', manage.keyword);
  if (manage.status) params.set('status', manage.status);

  let data;
  try {
    data = await apiRequest(`/equipments?${params.toString()}`);
  } catch (error) {
    if (seq !== state.renderSeq || !state.token) return;
    const summary = document.getElementById('manage-summary');
    if (summary) summary.textContent = '设备读取失败';
    const results = document.getElementById('manage-results');
    if (results) results.innerHTML = errorStateHTML(error);
    return;
  }
  if (seq !== state.renderSeq || !state.token) return;

  const items = data.list || [];
  manage.items = new Map(items.map((item) => [Number(item.id), item]));
  if (data.page && Number(data.page) !== manage.page) manage.page = Number(data.page);
  const total = Number(data.total || 0);
  const summary = document.getElementById('manage-summary');
  if (summary) summary.innerHTML = `共 <strong>${total}</strong> 台设备`;
  const results = document.getElementById('manage-results');
  if (!results) return;

  if (!items.length) {
    results.innerHTML = emptyStateHTML({
      iconName: 'toolbox',
      title: '没有找到设备',
      description: manage.keyword || manage.status
        ? '试试更换搜索词或状态筛选。'
        : '设备档案还是空的，可以先新增第一台设备。',
      action: '<button class="button button--primary" type="button" data-action="new-equipment">' + icon('plus') + ' 新增设备</button>',
    });
    return;
  }
  results.innerHTML = `
    <div class="manage-list">${items.map((item) => manageRowHTML(item)).join('')}</div>
    ${pagerHTML(total, manage.page, Number(data.size || manage.size), 'manage-page')}`;
}

function manageRowHTML(item) {
  const tone = deviceTone(item);
  return `
    <article class="manage-row">
      <div class="manage-main">
        <span class="manage-glyph${badgeClassTone(tone)}">${icon(deviceIcon(item))}</span>
        <div class="manage-title">
          <strong>${esc(item.name)}</strong>
          <span>${esc(item.model)} · ${esc(item.category || '未分类')} · ID ${esc(item.id)}</span>
        </div>
      </div>
      <div class="manage-label">
        <small>库存 / 可用</small>
        <strong>${esc(item.totalQuantity)} / ${esc(item.availableQuantity)}</strong>
      </div>
      <div class="manage-label">
        <small>设备状态</small>
        <div>${statusBadge(item.status)}</div>
      </div>
      <div class="manage-label">
        <small>最后更新</small>
        <strong>${esc(fmtDateShort(item.updatedAt))}</strong>
      </div>
      <button class="button button--secondary" type="button" data-action="edit-equipment" data-id="${Number(item.id)}">${icon('edit')} 编辑</button>
    </article>`;
}

/* ============================================================
   Modal framework
   ============================================================ */

function openModal(config) {
  const {
    kicker = 'DETAIL',
    title = '',
    subtitle = '',
    body = '',
    footer = '',
    size = '',
    onClose = null,
  } = config;

  closeModal();
  const root = el.modalRoot;
  if (!root) return null;

  root.innerHTML = `
    <div class="modal-backdrop">
      <section class="modal ${size}" role="dialog" aria-modal="true" aria-labelledby="modal-title">
        <header class="modal-head">
          <div>
            <p class="modal-kicker">${esc(kicker)}</p>
            <h2 class="modal-title" id="modal-title">${esc(title)}</h2>
            ${subtitle ? `<p class="modal-subtitle">${esc(subtitle)}</p>` : ''}
          </div>
          <button class="icon-button modal-close" type="button" data-modal-close aria-label="关闭对话框">${icon('close')}</button>
        </header>
        <div class="modal-body">${body}</div>
        ${footer ? `<footer class="modal-foot">${footer}</footer>` : ''}
      </section>
    </div>`;

  document.body.classList.add('modal-open');
  const backdrop = root.firstElementChild;
  const dialog = backdrop.querySelector('.modal');
  let closed = false;

  const close = () => {
    if (closed) return;
    closed = true;
    document.removeEventListener('keydown', onKeyDown);
    backdrop.classList.remove('is-open');
    setTimeout(() => {
      if (root.firstElementChild === backdrop) root.innerHTML = '';
      if (!root.firstElementChild) document.body.classList.remove('modal-open');
    }, 190);
    if (activeModal && activeModal.backdrop === backdrop) activeModal = null;
    if (typeof onClose === 'function') onClose();
  };

  const onKeyDown = (event) => {
    if (event.key === 'Escape') {
      event.preventDefault();
      close();
    }
  };

  const onBackdropClick = (event) => {
    if (event.target === backdrop) close();
  };

  root.querySelectorAll('[data-modal-close]').forEach((button) => {
    button.addEventListener('click', close);
  });
  backdrop.addEventListener('click', onBackdropClick);
  document.addEventListener('keydown', onKeyDown);

  activeModal = { backdrop, dialog, close };
  requestAnimationFrame(() => backdrop.classList.add('is-open'));
  setTimeout(() => {
    const field = dialog.querySelector('input:not([type="hidden"]):not(:disabled), select:not(:disabled), textarea:not(:disabled)');
    const button = dialog.querySelector('button:not(:disabled)');
    (field || button)?.focus({ preventScroll: true });
  }, 80);

  return { root, backdrop, dialog, close };
}

function closeModal() {
  if (!activeModal) return;
  const modal = activeModal;
  activeModal = null;
  modal.close();
}

function setModalError(selector, message = '', code = '') {
  const target = typeof selector === 'string' ? $(selector) : selector;
  if (!target) return;
  if (!message) {
    target.hidden = true;
    target.textContent = '';
    return;
  }
  target.hidden = false;
  target.innerHTML = `<span>${esc(message)}</span>${code ? `<span class="modal-error-code">${esc(code)}</span>` : ''}`;
}

function setButtonBusy(button, busy, label) {
  if (!button) return;
  button.disabled = busy;
  if (busy) {
    button.dataset.originalLabel = button.innerHTML;
    button.innerHTML = `<span class="spinner-border" aria-hidden="true"></span>${esc(label || '处理中…')}`;
  } else if (button.dataset.originalLabel) {
    button.innerHTML = button.dataset.originalLabel;
    delete button.dataset.originalLabel;
  }
}

function summaryBoxHTML(item, mode = 'equipment') {
  if (mode === 'equipment') {
    return `
      <div class="summary-box">
        <div class="summary-box-main">
          <span class="summary-box-glyph">${icon(deviceIcon(item))}</span>
          <span class="summary-box-title">
            <strong>${esc(item.name)}</strong>
            <small>${esc(item.model)} · ID ${esc(item.id)}</small>
          </span>
          ${statusBadge(item.status)}
        </div>
        <div class="summary-details">
          <div><span>总数量</span><strong>${esc(item.totalQuantity)} 台</strong></div>
          <div><span>当前可用</span><strong>${esc(item.availableQuantity)} 台</strong></div>
          <div><span>分类</span><strong>${esc(item.category || '未分类')}</strong></div>
          <div><span>位置备注</span><strong>${esc(item.remark || '—')}</strong></div>
        </div>
      </div>`;
  }

  const req = item;
  return `
    <div class="summary-box">
      <div class="summary-box-main">
        <span class="summary-box-glyph">${icon(deviceIcon({ name: req.equipmentName, model: req.equipmentModel }))}</span>
        <span class="summary-box-title">
          <strong>${esc(req.equipmentName)}</strong>
          <small>${esc(req.equipmentModel)} · REQ-${String(req.id).padStart(6, '0')}</small>
        </span>
        ${stateBadge(req.state)}
      </div>
      <div class="summary-details">
        <div><span>申请人</span><strong>${esc(req.username)}</strong></div>
        <div><span>数量</span><strong>${esc(req.quantity)} 台</strong></div>
        <div><span>开始时间</span><strong>${esc(fmtDateTime(req.startTime))}</strong></div>
        <div><span>结束时间</span><strong>${esc(fmtDateTime(req.endTime))}</strong></div>
        <div><span>用途</span><strong>${esc(req.purpose)}</strong></div>
        <div><span>创建时间</span><strong>${esc(fmtDateTime(req.createdAt))}</strong></div>
      </div>
    </div>`;
}

/* ============================================================
   Borrow dialog
   ============================================================ */

function openBorrowDialog(equipment) {
  const defaults = defaultBorrowTimes();
  const canPrefillCatalogWindow = state.catalog.windowStart && state.catalog.windowEnd;
  const startValue = canPrefillCatalogWindow ? toLocalInput(state.catalog.windowStart) : defaults.start;
  const endValue = canPrefillCatalogWindow ? toLocalInput(state.catalog.windowEnd) : defaults.end;
  const key = newIdempotencyKey();
  const total = Number(equipment.totalQuantity || 1);

  const modal = openModal({
    kicker: 'NEW REQUEST',
    title: '提交借用申请',
    subtitle: '填写使用时段与用途，提交后进入设备管理员审批队列。',
    body: `
      ${summaryBoxHTML(equipment, 'equipment')}
      <form id="borrow-form" novalidate>
        <div class="field">
          <span class="field-label">借用数量 <em>（1～${total} 台）</em></span>
          <input id="borrow-quantity" type="number" min="1" max="${total}" step="1" value="1" inputmode="numeric">
        </div>
        <div class="form-grid">
          <label class="field">
            <span class="field-label">开始时间</span>
            <input id="borrow-start" type="datetime-local" step="60" value="${esc(startValue)}">
          </label>
          <label class="field">
            <span class="field-label">结束时间</span>
            <input id="borrow-end" type="datetime-local" step="60" value="${esc(endValue)}">
          </label>
        </div>
        <label class="field">
          <span class="field-label">借用用途</span>
          <textarea id="borrow-purpose" maxlength="200" rows="3" placeholder="例如：模电实验课程，需要观察 10MHz 以下信号…"></textarea>
          <span class="field-hint">1～200 字；请简要说明实验内容或使用场景。</span>
        </label>
        <div class="form-notice">
          ${icon('info')}
          <span>时间区间为左闭右开，单次跨度不超过 7 天，开始时间不得早于当前时间 5 分钟之前。待审批申请即占用名额。</span>
        </div>
        <div id="borrow-form-error" class="form-error-inline" hidden></div>
      </form>`,
    footer: `
      <span class="modal-foot-info">设备 ID ${esc(equipment.id)} · 总库存 ${total} 台</span>
      <button class="button button--ghost" type="button" data-modal-close>取消</button>
      <button class="button button--primary" id="borrow-submit" type="submit" form="borrow-form">${icon('arrowRight')} 提交申请</button>`,
  });
  if (!modal) return;

  const form = $('#borrow-form', modal.dialog);
  const submit = $('#borrow-submit', modal.dialog);
  const errorBox = $('#borrow-form-error', modal.dialog);
  let busy = false;

  form.addEventListener('submit', async (event) => {
    event.preventDefault();
    if (busy) return;
    setModalError(errorBox);

    const quantity = Number($('#borrow-quantity', form).value);
    const startInput = $('#borrow-start', form).value;
    const endInput = $('#borrow-end', form).value;
    const purpose = $('#borrow-purpose', form).value.trim();

    if (!Number.isInteger(quantity) || quantity < 1 || quantity > total) {
      setModalError(errorBox, `借用数量须为 1～${total} 之间的整数。`, 'VALIDATION_FAILED');
      return;
    }
    if (!startInput || !endInput) {
      setModalError(errorBox, '请选择完整的开始时间和结束时间。', 'VALIDATION_FAILED');
      return;
    }
    const start = new Date(startInput);
    const end = new Date(endInput);
    if (Number.isNaN(start.getTime()) || Number.isNaN(end.getTime())) {
      setModalError(errorBox, '时间格式不正确。', 'VALIDATION_FAILED');
      return;
    }
    if (end.getTime() <= start.getTime()) {
      setModalError(errorBox, '结束时间必须晚于开始时间。', 'INVALID_TIME_RANGE');
      return;
    }
    if (start.getTime() < Date.now() - 5 * 60 * 1000) {
      setModalError(errorBox, '开始时间不得早于当前时间 5 分钟之前。', 'INVALID_TIME_RANGE');
      return;
    }
    if (end.getTime() - start.getTime() > 7 * 24 * 60 * 60 * 1000) {
      setModalError(errorBox, '单次借用跨度不能超过 7 天。', 'INVALID_TIME_RANGE');
      return;
    }
    if (!purpose) {
      setModalError(errorBox, '请填写借用用途。', 'VALIDATION_FAILED');
      return;
    }
    if (charLength(purpose) > 200) {
      setModalError(errorBox, '借用用途不能超过 200 字。', 'VALIDATION_FAILED');
      return;
    }

    busy = true;
    setButtonBusy(submit, true, '提交中…');
    const payload = {
      equipmentId: Number(equipment.id),
      quantity,
      startTime: start.toISOString(),
      endTime: end.toISOString(),
      purpose,
    };

    try {
      const created = await apiRequest('/borrow-requests', {
        method: 'POST',
        body: payload,
        idempotencyKey: key,
      });
      modal.close();
      toast(`借用申请 #${created.id} 已提交，等待审批。`, {
        title: '申请已提交',
        meta: 'PENDING',
      });
      reloadCurrentView();
    } catch (error) {
      if (!(error instanceof ApiError) || error.code !== 'UNAUTHORIZED') {
        setModalError(errorBox, error.message || '提交失败，请稍后重试。', errorMeta(error));
      }
      busy = false;
      setButtonBusy(submit, false);
      if (!state.token) modal.close();
    }
  });
}

/* ============================================================
   Equipment create/edit dialog
   ============================================================ */

function openEquipmentDialog(equipment = null) {
  const editing = Boolean(equipment);
  const status = equipment?.status || 'AVAILABLE';
  const isRetired = editing && status === 'RETIRED';
  const key = editing ? '' : newIdempotencyKey();

  const statusOptions = editing
    ? [
        option('AVAILABLE', '可借', status),
        option('MAINTENANCE', '维修中', status),
        option('RETIRED', '已报废', status),
      ].join('')
    : [
        option('AVAILABLE', '可借', status),
        option('MAINTENANCE', '维修中', status),
      ].join('');

  const modal = openModal({
    kicker: editing ? 'EDIT EQUIPMENT' : 'NEW EQUIPMENT',
    title: editing ? '编辑设备' : '新增设备',
    subtitle: editing ? '修改设备档案、库存或运行状态。' : '完善设备信息后，师生即可在目录中看到并申请借用。',
    size: 'modal--wide',
    body: `
      <form id="equipment-form" novalidate>
        <div class="form-grid">
          <label class="field">
            <span class="field-label">设备名称 <em>*</em></span>
            <input id="equipment-name" type="text" maxlength="64" required value="${esc(equipment?.name || '')}" placeholder="例如：示波器">
          </label>
          <label class="field">
            <span class="field-label">型号 <em>*</em></span>
            <input id="equipment-model" type="text" maxlength="64" required value="${esc(equipment?.model || '')}" placeholder="例如：DS1102Z-E">
          </label>
          <label class="field">
            <span class="field-label">分类</span>
            <input id="equipment-category" type="text" maxlength="32" value="${esc(equipment?.category || '')}" placeholder="例如：仪器">
          </label>
          <label class="field">
            <span class="field-label">总数量 <em>*</em></span>
            <input id="equipment-total" type="number" min="1" max="999" step="1" required value="${esc(equipment?.totalQuantity ?? 1)}" inputmode="numeric">
          </label>
          <label class="field">
            <span class="field-label">设备状态</span>
            <select id="equipment-status" ${isRetired ? 'disabled' : ''}>${statusOptions}</select>
            ${isRetired ? '<span class="field-hint">已报废设备为终态，不能恢复为其他状态。</span>' : ''}
          </label>
          <label class="field">
            <span class="field-label">位置备注</span>
            <input id="equipment-remark" type="text" maxlength="255" value="${esc(equipment?.remark || '')}" placeholder="例如：A-301 实验台">
          </label>
        </div>
        <div class="form-notice">
          ${icon('info')}
          <span>${editing
            ? '存在有效申请时不能减少总数量，也不能将设备转为已报废；维修中或已报废不影响已有申请。'
            : '新增设备默认可借。同名同型号的设备只能存在一台（按精确名称与型号判断）。'}</span>
        </div>
        <div id="equipment-form-error" class="form-error-inline" hidden></div>
      </form>`,
    footer: `
      <span class="modal-foot-info">${editing ? `设备 ID ${esc(equipment.id)}` : '新建设备档案'}</span>
      <button class="button button--ghost" type="button" data-modal-close>取消</button>
      <button class="button button--primary" id="equipment-submit" type="submit" form="equipment-form">${icon(editing ? 'check' : 'plus')} ${editing ? '保存修改' : '创建设备'}</button>`,
  });
  if (!modal) return;

  const form = $('#equipment-form', modal.dialog);
  const submit = $('#equipment-submit', modal.dialog);
  const errorBox = $('#equipment-form-error', modal.dialog);
  let busy = false;

  form.addEventListener('submit', async (event) => {
    event.preventDefault();
    if (busy) return;
    setModalError(errorBox);

    const name = $('#equipment-name', form).value.trim();
    const model = $('#equipment-model', form).value.trim();
    const category = $('#equipment-category', form).value.trim();
    const total = Number($('#equipment-total', form).value);
    const newStatus = $('#equipment-status', form).value;
    const remark = $('#equipment-remark', form).value.trim();

    if (!name || charLength(name) > 64) {
      setModalError(errorBox, '设备名称须为 1～64 字。', 'VALIDATION_FAILED');
      return;
    }
    if (!model || charLength(model) > 64) {
      setModalError(errorBox, '型号须为 1～64 字。', 'VALIDATION_FAILED');
      return;
    }
    if (charLength(category) > 32) {
      setModalError(errorBox, '分类不能超过 32 字。', 'VALIDATION_FAILED');
      return;
    }
    if (!Number.isInteger(total) || total < 1 || total > 999) {
      setModalError(errorBox, '总数量须为 1～999 的整数。', 'VALIDATION_FAILED');
      return;
    }
    if (charLength(remark) > 255) {
      setModalError(errorBox, '位置备注不能超过 255 字。', 'VALIDATION_FAILED');
      return;
    }
    if (!['AVAILABLE', 'MAINTENANCE', 'RETIRED'].includes(newStatus)) {
      setModalError(errorBox, '设备状态不合法。', 'VALIDATION_FAILED');
      return;
    }

    busy = true;
    setButtonBusy(submit, true, editing ? '保存中…' : '创建中…');
    const payload = { name, model, category, totalQuantity: total, status: newStatus, remark };

    try {
      if (editing) {
        await apiRequest(`/equipments/${Number(equipment.id)}`, {
          method: 'PATCH',
          body: payload,
        });
        toast(`设备「${name}」已更新。`, { title: '已保存' });
      } else {
        await apiRequest('/equipments', {
          method: 'POST',
          body: payload,
          idempotencyKey: key,
        });
        toast(`设备「${name}」已创建。`, { title: '新增成功' });
      }
      modal.close();
      reloadCurrentView();
    } catch (error) {
      if (!(error instanceof ApiError) || error.code !== 'UNAUTHORIZED') {
        setModalError(errorBox, error.message || '保存失败，请稍后重试。', errorMeta(error));
      }
      busy = false;
      setButtonBusy(submit, false);
      if (!state.token) modal.close();
    }
  });
}

/* ============================================================
   Review dialog
   ============================================================ */

function openReviewDialog(req) {
  let decision = 'APPROVED';
  const modal = openModal({
    kicker: 'REVIEW REQUEST',
    title: '审批借用申请',
    subtitle: `申请人 ${req.username} · ${req.quantity} 台 · ${fmtWindow(req.startTime, req.endTime)}`,
    body: `
      ${summaryBoxHTML(req, 'request')}
      <div class="review-options" role="group" aria-label="审批结论">
        <button class="review-option is-selected" type="button" data-decision="APPROVED" aria-pressed="true">
          <span class="review-option-icon">${icon('check')}</span>
          <strong>通过申请</strong>
          <small>保留名额占用，等待领取。</small>
        </button>
        <button class="review-option is-reject" type="button" data-decision="REJECTED" aria-pressed="false">
          <span class="review-option-icon">${icon('xcircle')}</span>
          <strong>驳回申请</strong>
          <small>释放该时段名额，并记录理由。</small>
        </button>
      </div>
      <label class="field" id="review-reason-field" hidden>
        <span class="field-label">驳回理由 <em>*</em></span>
        <textarea id="review-reason" maxlength="200" rows="3" placeholder="例如：同一时段设备已安排校准"></textarea>
        <span class="field-hint">1～200 字，仅驳回时需要填写。</span>
      </label>
      <div id="review-form-error" class="form-error-inline" hidden></div>`,
    footer: `
      <span class="modal-foot-info">${req.state === 'PENDING' ? '审批后不可撤销' : ''}</span>
      <button class="button button--ghost" type="button" data-modal-close>取消</button>
      <button class="button button--primary" id="review-submit" type="button">${icon('check')} 通过申请</button>`,
  });
  if (!modal) return;

  const submit = $('#review-submit', modal.dialog);
  const errorBox = $('#review-form-error', modal.dialog);
  const reasonField = $('#review-reason-field', modal.dialog);
  const reasonInput = $('#review-reason', modal.dialog);
  let busy = false;

  const selectDecision = (value) => {
    decision = value;
    modal.dialog.querySelectorAll('[data-decision]').forEach((button) => {
      const selected = button.dataset.decision === value;
      button.classList.toggle('is-selected', selected);
      button.setAttribute('aria-pressed', String(selected));
    });
    reasonField.hidden = value !== 'REJECTED';
    submit.className = `button ${value === 'REJECTED' ? 'button--danger' : 'button--primary'}`;
    submit.innerHTML = value === 'REJECTED'
      ? `${icon('xcircle')} 确认驳回`
      : `${icon('check')} 通过申请`;
    setModalError(errorBox);
    if (value === 'REJECTED') setTimeout(() => reasonInput.focus(), 40);
  };

  modal.dialog.querySelectorAll('[data-decision]').forEach((button) => {
    button.addEventListener('click', () => selectDecision(button.dataset.decision));
  });

  submit.addEventListener('click', async () => {
    if (busy) return;
    setModalError(errorBox);
    const reason = reasonInput.value.trim();
    if (decision === 'REJECTED') {
      if (!reason) {
        setModalError(errorBox, '驳回申请时必须填写理由。', 'VALIDATION_FAILED');
        return;
      }
      if (charLength(reason) > 200) {
        setModalError(errorBox, '驳回理由不能超过 200 字。', 'VALIDATION_FAILED');
        return;
      }
    }

    busy = true;
    setButtonBusy(submit, true, '提交中…');
    try {
      const updated = await apiRequest(`/borrow-requests/${Number(req.id)}/review`, {
        method: 'POST',
        body: decision === 'REJECTED' ? { decision, reason } : { decision },
      });
      modal.close();
      toast(`申请 #${req.id} 已${decision === 'REJECTED' ? '驳回' : '通过'}。`, {
        title: decision === 'REJECTED' ? '已驳回' : '已通过',
        meta: updated.state,
      });
      reloadCurrentView();
    } catch (error) {
      if (!(error instanceof ApiError) || error.code !== 'UNAUTHORIZED') {
        setModalError(errorBox, error.message || '审批失败，请稍后重试。', errorMeta(error));
      }
      busy = false;
      setButtonBusy(submit, false);
      if (!state.token) modal.close();
    }
  });
}

/* ============================================================
   Confirmation + request actions
   ============================================================ */

function confirmDialog(config) {
  const {
    title,
    message,
    detail = '',
    confirmLabel = '确认',
    tone = 'primary',
    iconName = 'alert',
  } = config;

  return new Promise((resolve) => {
    let resolved = false;
    const modal = openModal({
      kicker: 'PLEASE CONFIRM',
      title: '操作确认',
      size: 'modal--small',
      body: `
        <div class="confirm-copy">
          <span class="confirm-glyph${tone === 'danger' ? ' confirm-glyph--danger' : ''}">${icon(iconName)}</span>
          <h3>${esc(title)}</h3>
          <p>${esc(message)}</p>
          ${detail ? `<span class="confirm-detail">${detail}</span>` : ''}
        </div>`,
      footer: `
        <button class="button button--ghost" type="button" data-modal-close>返回</button>
        <button class="button ${tone === 'danger' ? 'button--danger' : 'button--primary'}" id="confirm-action" type="button">${esc(confirmLabel)}</button>`,
      onClose: () => {
        if (!resolved) {
          resolved = true;
          resolve(false);
        }
      },
    });
    if (!modal) {
      resolve(false);
      return;
    }
    // The close button in the modal header also needs to resolve the promise.
    modal.dialog.querySelector('.modal-close')?.addEventListener('click', () => {
      if (!resolved) {
        resolved = true;
        resolve(false);
      }
    });
    modal.dialog.querySelector('#confirm-action')?.addEventListener('click', () => {
      if (resolved) return;
      resolved = true;
      modal.close();
      resolve(true);
    });
  });
}

function requestFromState(id, collection) {
  return collection.get(Number(id));
}

async function cancelRequest(id) {
  const req = requestFromState(id, state.my.items);
  if (!req) return;
  const confirmed = await confirmDialog({
    title: '取消这条借用申请？',
    message: '取消后该时段名额会立即释放，当前申请将进入终态，不能恢复。',
    detail: `<strong>${esc(req.equipmentName)}</strong><small>${esc(fmtWindow(req.startTime, req.endTime))}</small>`,
    confirmLabel: '确认取消',
    tone: 'danger',
    iconName: 'xcircle',
  });
  if (!confirmed) return;
  try {
    await apiRequest(`/borrow-requests/${Number(id)}/cancel`, { method: 'POST' });
    toast('申请已取消，名额已释放。', { title: '已取消', meta: 'CANCELLED' });
    reloadCurrentView();
  } catch (error) {
    notifyError(error);
  }
}

async function pickupRequest(id) {
  const req = requestFromState(id, state.admin.items);
  if (!req) return;
  const confirmed = await confirmDialog({
    title: '确认已经领取设备？',
    message: '领取后申请将进入「使用中」，归还前会持续占用该时段名额。',
    detail: `<strong>${esc(req.equipmentName)}</strong><small>${esc(req.username)} · ${req.quantity} 台</small>`,
    confirmLabel: '确认领取',
    iconName: 'inbox',
  });
  if (!confirmed) return;
  try {
    await apiRequest(`/borrow-requests/${Number(id)}/pickup`, { method: 'POST' });
    toast('设备已领取，申请进入使用中。', { title: '领取成功', meta: 'BORROWED' });
    reloadCurrentView();
  } catch (error) {
    notifyError(error);
  }
}

async function returnRequest(id) {
  const req = requestFromState(id, state.admin.items);
  if (!req) return;
  const confirmed = await confirmDialog({
    title: '确认设备已经归还？',
    message: req.overdue
      ? `该申请已逾期 ${Number(req.overdueDays || 0)} 天，归还后逾期记录仍会保留。`
      : '归还后申请进入终态，该时段名额会立即释放。',
    detail: `<strong>${esc(req.equipmentName)}</strong><small>${esc(req.username)} · ${req.quantity} 台</small>`,
    confirmLabel: '确认归还',
    iconName: 'undo',
  });
  if (!confirmed) return;
  try {
    await apiRequest(`/borrow-requests/${Number(id)}/return`, { method: 'POST' });
    toast('设备已归还，名额已释放。', { title: '归还成功', meta: 'RETURNED' });
    reloadCurrentView();
  } catch (error) {
    notifyError(error);
  }
}

/* ============================================================
   View events
   ============================================================ */

async function onViewClick(event) {
  const actionEl = event.target.closest('[data-action]');
  if (!actionEl || !el.viewContainer.contains(actionEl)) return;
  const action = actionEl.dataset.action;
  const id = Number(actionEl.dataset.id || 0);

  switch (action) {
    case 'refresh-catalog':
    case 'retry-view':
      reloadCurrentView();
      break;

    case 'toggle-catalog-time': {
      state.catalog.windowOpen = !state.catalog.windowOpen;
      const panel = document.getElementById('catalog-time-filter');
      if (panel) panel.hidden = !state.catalog.windowOpen;
      actionEl.classList.toggle('is-active', state.catalog.windowOpen || Boolean(state.catalog.windowStart));
      actionEl.setAttribute('aria-expanded', String(state.catalog.windowOpen));
      if (state.catalog.windowOpen) {
        const startInput = document.getElementById('catalog-start');
        const endInput = document.getElementById('catalog-end');
        if (startInput && !startInput.value) {
          const defaults = defaultBorrowTimes();
          startInput.value = defaults.start;
          endInput.value = defaults.end;
        }
        startInput?.focus();
      }
      break;
    }

    case 'apply-catalog-time': {
      const startInput = document.getElementById('catalog-start');
      const endInput = document.getElementById('catalog-end');
      const start = startInput?.value ? new Date(startInput.value) : null;
      const end = endInput?.value ? new Date(endInput.value) : null;
      if (!start || !end || Number.isNaN(start.getTime()) || Number.isNaN(end.getTime())) {
        toast('请选择完整的开始时间和结束时间。', { type: 'error', title: '时间不完整' });
        return;
      }
      if (end.getTime() <= start.getTime()) {
        toast('结束时间必须晚于开始时间。', { type: 'error', title: '时间范围无效' });
        return;
      }
      state.catalog.windowOpen = true;
      state.catalog.windowStart = start.toISOString();
      state.catalog.windowEnd = end.toISOString();
      state.catalog.page = 1;
      reloadCurrentView();
      break;
    }

    case 'clear-catalog-time':
      state.catalog.windowStart = '';
      state.catalog.windowEnd = '';
      state.catalog.windowOpen = false;
      state.catalog.page = 1;
      reloadCurrentView();
      break;

    case 'clear-catalog-filters':
      state.catalog.keyword = '';
      state.catalog.status = '';
      state.catalog.windowStart = '';
      state.catalog.windowEnd = '';
      state.catalog.windowOpen = false;
      state.catalog.page = 1;
      reloadCurrentView();
      break;

    case 'catalog-page':
      state.catalog.page = Number(actionEl.dataset.page || 1);
      reloadCurrentView();
      break;

    case 'borrow': {
      const equipment = state.catalog.items.get(id);
      if (equipment) openBorrowDialog(equipment);
      break;
    }

    case 'edit-equipment': {
      const equipment = state.manage.items.get(id) || state.catalog.items.get(id);
      if (equipment) openEquipmentDialog(equipment);
      break;
    }

    case 'new-equipment':
      openEquipmentDialog();
      break;

    case 'refresh-my':
      reloadCurrentView();
      break;

    case 'refresh-admin':
      reloadCurrentView();
      break;

    case 'refresh-manage':
      reloadCurrentView();
      break;

    case 'my-page':
      state.my.page = Number(actionEl.dataset.page || 1);
      reloadCurrentView();
      break;

    case 'admin-page':
      state.admin.page = Number(actionEl.dataset.page || 1);
      reloadCurrentView();
      break;

    case 'manage-page':
      state.manage.page = Number(actionEl.dataset.page || 1);
      reloadCurrentView();
      break;

    case 'cancel-request':
      cancelRequest(id);
      break;

    case 'review-request': {
      const req = state.admin.items.get(id);
      if (req) openReviewDialog(req);
      break;
    }

    case 'pickup-request':
      pickupRequest(id);
      break;

    case 'return-request':
      returnRequest(id);
      break;

    case 'go-catalog':
      navigate('catalog');
      break;

    default:
      break;
  }
}

function onViewSubmit(event) {
  if (!el.viewContainer.contains(event.target)) return;

  if (event.target.id === 'catalog-search-form') {
    event.preventDefault();
    state.catalog.keyword = ($('#catalog-keyword')?.value || '').trim();
    state.catalog.page = 1;
    reloadCurrentView();
    return;
  }

  if (event.target.id === 'manage-search-form') {
    event.preventDefault();
    state.manage.keyword = ($('#manage-keyword')?.value || '').trim();
    state.manage.page = 1;
    reloadCurrentView();
  }
}

function onViewChange(event) {
  const filter = event.target.closest('[data-filter]');
  if (!filter) return;
  const value = filter.value;

  switch (filter.dataset.filter) {
    case 'catalog-status':
      state.catalog.status = value;
      state.catalog.page = 1;
      reloadCurrentView();
      break;
    case 'my-state':
      state.my.filterState = value;
      state.my.page = 1;
      reloadCurrentView();
      break;
    case 'admin-state':
      state.admin.filterState = value;
      state.admin.page = 1;
      reloadCurrentView();
      break;
    case 'manage-status':
      state.manage.status = value;
      state.manage.page = 1;
      reloadCurrentView();
      break;
    default:
      break;
  }
}

/* ============================================================
   Static event wiring / bootstrap
   ============================================================ */

function cacheElements() {
  el.body = document.body;
  el.bootScreen = document.getElementById('boot-screen');
  el.loginView = document.getElementById('login-view');
  el.workspace = document.getElementById('workspace');
  el.loginForm = document.getElementById('login-form');
  el.loginUsername = document.getElementById('login-username');
  el.loginPassword = document.getElementById('login-password');
  el.loginSubmit = document.getElementById('login-submit');
  el.loginError = document.getElementById('login-error');
  el.passwordToggle = document.getElementById('password-toggle');
  el.userName = document.getElementById('user-name');
  el.userRole = document.getElementById('user-role');
  el.userAvatar = document.getElementById('user-avatar');
  el.topRoleBadge = document.getElementById('top-role-badge');
  el.pageKicker = document.getElementById('page-kicker');
  el.pageTitle = document.getElementById('page-title');
  el.viewContainer = document.getElementById('view-container');
  el.mainNav = document.getElementById('main-nav');
  el.clockDate = document.getElementById('clock-date');
  el.clockTime = document.getElementById('clock-time');
  el.modalRoot = document.getElementById('modal-root');
  el.toastRoot = document.getElementById('toast-root');
}

function bindStaticEvents() {
  el.loginForm?.addEventListener('submit', handleLogin);

  el.passwordToggle?.addEventListener('click', () => {
    const input = el.loginPassword;
    if (!input || !el.passwordToggle) return;
    const visible = input.type === 'password';
    input.type = visible ? 'text' : 'password';
    el.passwordToggle.dataset.visible = String(visible);
    el.passwordToggle.setAttribute('aria-label', visible ? '隐藏密码' : '显示密码');
    input.focus();
  });

  document.querySelectorAll('.demo-account').forEach((button) => {
    button.addEventListener('click', () => {
      document.querySelectorAll('.demo-account').forEach((item) => item.classList.remove('is-selected'));
      button.classList.add('is-selected');
      if (el.loginUsername) el.loginUsername.value = button.dataset.demoUser || '';
      if (el.loginPassword) el.loginPassword.value = button.dataset.demoPassword || '';
      setLoginError('');
      el.loginSubmit?.focus();
    });
  });

  el.mainNav?.addEventListener('click', (event) => {
    const button = event.target.closest('[data-view]');
    if (!button) return;
    navigate(button.dataset.view);
  });

  document.getElementById('logout-button')?.addEventListener('click', logout);
  document.getElementById('mobile-logout')?.addEventListener('click', logout);

  el.viewContainer?.addEventListener('click', onViewClick);
  el.viewContainer?.addEventListener('submit', onViewSubmit);
  el.viewContainer?.addEventListener('change', onViewChange);
}

function init() {
  cacheElements();
  bindStaticEvents();

  if (!window.fetch || !window.URLSearchParams) {
    hideBoot();
    showLogin('当前浏览器版本过低，请使用现代浏览器访问。');
    return;
  }

  updateClock();
  el.loginUsername?.focus();
  restoreSession();

  window.addEventListener('unhandledrejection', (event) => {
    if (event.reason instanceof Error) {
      console.error('[LabBorrow] unhandled rejection', event.reason);
    }
  });
}

if (document.readyState === 'loading') {
  document.addEventListener('DOMContentLoaded', init, { once: true });
} else {
  init();
}
