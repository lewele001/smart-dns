// DNS Smart Router Admin - 共用工具函数

const api = {
  async request(method, path, body) {
    const opts = { method, headers: {} };
    if (body !== undefined) {
      opts.headers['Content-Type'] = 'application/json';
      opts.body = JSON.stringify(body);
    }
    const r = await fetch(path, opts);
    if (r.status === 401) {
      window.location.href = '/login.html';
      return null;
    }
    return r.json();
  },
  get:  (path)       => api.request('GET',    path),
  post: (path, body) => api.request('POST',   path, body),
  put:  (path, body) => api.request('PUT',    path, body),
  del:  (path)       => api.request('DELETE', path),
};

function initNav() {
  const path = window.location.pathname;
  document.querySelectorAll('.nav-link').forEach(a => {
    if (a.getAttribute('href') === path) {
      a.classList.add('bg-indigo-700');
    }
  });

  document.getElementById('logout-btn')?.addEventListener('click', async () => {
    await api.post('/api/logout');
    window.location.href = '/login.html';
  });
}

function formatUptime(seconds) {
  const d = Math.floor(seconds / 86400);
  const h = Math.floor((seconds % 86400) / 3600);
  const m = Math.floor((seconds % 3600) / 60);
  const s = Math.floor(seconds % 60);
  if (d > 0) return `${d}d ${h}h ${m}m`;
  if (h > 0) return `${h}h ${m}m ${s}s`;
  return `${m}m ${s}s`;
}

function showToast(msg, type = 'success') {
  const toast = document.createElement('div');
  const color = type === 'success' ? 'bg-green-500' : 'bg-red-500';
  toast.className = `fixed top-4 right-4 ${color} text-white px-4 py-2 rounded shadow-lg z-50 transition-opacity`;
  toast.textContent = msg;
  document.body.appendChild(toast);
  setTimeout(() => { toast.style.opacity = '0'; setTimeout(() => toast.remove(), 400); }, 3000);
}

function healthBadge(healthy) {
  return healthy
    ? `<span class="px-2 py-0.5 rounded text-xs font-semibold bg-green-100 text-green-800">HEALTHY</span>`
    : `<span class="px-2 py-0.5 rounded text-xs font-semibold bg-red-100 text-red-800">UNHEALTHY</span>`;
}
