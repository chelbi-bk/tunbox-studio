let vms = [];
let selectedName = null;
let viewMode = 'dashboard'; // 'dashboard', 'vm', 'native'
let diagData = null;
let toastTimer = null;
let linuxPollTimer = null;
let lastConsoleLen = -1;

function esc(str) {
  return String(str ?? '')
    .replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;');
}

function showToast(msg, isError = false) {
  const el = document.getElementById('toast');
  el.textContent = msg;
  el.classList.toggle('error', isError);
  el.classList.remove('hidden');
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => el.classList.add('hidden'), 5000);
}

async function api(url, options = {}) {
  const res = await fetch(url, options);
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(data.error || 'Ghalta ma n3arfouhech');
  return data;
}

function setView(mode) {
  viewMode = mode;
  document.getElementById('dashboard-view').classList.toggle('hidden', mode !== 'dashboard');
  document.getElementById('vm-detail').classList.toggle('hidden', mode !== 'vm');
  document.getElementById('native-view').classList.toggle('hidden', mode !== 'native');

  document.getElementById('btn-nav-dash').classList.toggle('active', mode === 'dashboard');
  document.getElementById('btn-open-native').classList.toggle('active', mode === 'native');

  if (mode === 'native') startLinuxPolling();
  else stopLinuxPolling();
}

function goDashboard() {
  selectedName = null;
  renderSidebar();
  setView('dashboard');
}

document.getElementById('btn-home').addEventListener('click', goDashboard);
document.getElementById('btn-nav-dash').addEventListener('click', goDashboard);

async function loadDiagnostic(openModal = false) {
  try {
    const d = await api('/api/diag');
    diagData = d;
    const hv = d.hyperv_cap || {};
    const nc = d.native_cap || {};

    // Mini status bar
    const dotHv = document.getElementById('dot-hv');
    const dotTc = document.getElementById('dot-tc');
    const dotQm = document.getElementById('dot-qm');
    dotHv.className = 'mini-pill ' + (hv.available ? 'ok' : 'warn');
    dotTc.className = 'mini-pill ' + (nc.supported ? 'ok' : 'warn');
    dotQm.className = 'mini-pill ' + (d.pret ? 'ok' : 'warn');

    // Dashboard engine badges
    const bHv = document.getElementById('dash-hv-badge');
    bHv.textContent = hv.available ? 'Prêt (0% QEMU)' : (hv.needs_admin ? 'Admin requis' : 'À activer');
    bHv.className = 'badge ' + (hv.available ? 'running' : 'paused');
    document.getElementById('dash-hv-msg').textContent = hv.message || '';

    const bQm = document.getElementById('dash-qm-badge');
    bQm.textContent = d.pret ? 'Option Prête' : 'Non installé';
    bQm.className = 'badge ' + (d.pret ? 'running' : 'stopped');

    const bTc = document.getElementById('dash-tc-badge');
    bTc.textContent = nc.supported ? 'WHPX Actif' : 'Inactif';
    bTc.className = 'badge ' + (nc.supported ? 'running' : 'paused');

    // Setup card if Hyper-V needs admin or activation
    const setupCard = document.getElementById('hv-setup-card');
    if (!hv.available) {
      setupCard.classList.remove('hidden');
      document.getElementById('hv-setup-text').textContent = hv.message || '';
      document.getElementById('hv-setup-cmd').textContent = hv.needs_admin
        ? 'Relance tunbox.exe et accepte la demande Administrateur Windows (UAC)'
        : (hv.enable_hint || 'Enable-WindowsOptionalFeature -Online -FeatureName Microsoft-Hyper-V -All');
    } else {
      setupCard.classList.add('hidden');
    }

    if (openModal) {
      const box = document.getElementById('diag-content');
      box.innerHTML = [
        ['Système Hôte', `${d.os} (${d.arch}) — ${d.cpu_hote} cœurs CPU`],
        ['1. Moteur Natif Hyper-V (Type 1)', hv.message || 'N/A'],
        ['2. TunCore Silicium (WHPX)', nc.message || 'N/A'],
        ['3. QEMU Turbo (Option)', d.qemu_path ? `${d.qemu_path} (${d.qemu_version})` : 'Non installé (optionnel)'],
        ['Dossier VMs QEMU', d.dossier_vms]
      ].map(([k, v]) => `<div class="kv-key">${esc(k)}</div><div class="kv-val">${esc(v)}</div>`).join('');
      document.getElementById('modal-diag').classList.remove('hidden');
    }
  } catch (err) {
    if (openModal) showToast(err.message, true);
  }
}

async function refreshVMs() {
  try {
    vms = await api('/api/vms');
    renderSidebar();
    updateDashboardKPIs();
    if (viewMode === 'vm' && selectedName) {
      const found = vms.find(v => v.ism === selectedName);
      if (found) renderDetail(found);
      else { selectedName = null; setView('dashboard'); }
    }
  } catch (_) {}
}

function updateDashboardKPIs() {
  document.getElementById('kpi-total').textContent = String(vms.length);
  document.getElementById('kpi-running').textContent = String(vms.filter(v => v.etat_code === 'running').length);
  document.getElementById('kpi-hv').textContent = String(vms.filter(v => v.engine === 'hyperv').length);
  document.getElementById('kpi-qm').textContent = String(vms.filter(v => v.engine === 'qemu').length);
}

function renderSidebar() {
  const list = document.getElementById('vm-list');
  if (vms.length === 0) {
    list.innerHTML = '<div class="empty-side">Ma famma 7atta VM taw. Clique 3la "+ Asna3 VM Jdida".</div>';
    return;
  }
  list.innerHTML = '';
  vms.forEach(v => {
    const item = document.createElement('div');
    item.className = 'vm-item' + (v.ism === selectedName ? ' active' : '');
    const engChip = v.engine === 'hyperv'
      ? '<span class="tiny-eng tiny-hv">HV</span>'
      : '<span class="tiny-eng tiny-qm">QEMU</span>';
    item.innerHTML = `
      <div>
        <div class="vm-item-name">${engChip} ${esc(v.ism)}</div>
        <div class="vm-item-sub">${esc(v.type_os)} · ${v.mokh} vCPU · ${v.dhakra_mb} Mo</div>
      </div>
      <span class="dot ${esc(v.etat_code)}" title="${esc(v.etat)}"></span>
    `;
    item.addEventListener('click', () => selectVM(v.ism));
    list.appendChild(item);
  });
}

function selectVM(ism) {
  selectedName = ism;
  const v = vms.find(x => x.ism === ism);
  if (!v) return;
  setView('vm');
  renderSidebar();
  renderDetail(v);
  fillSettingsForm(v);
  loadSnapshots(ism);
  loadLogs(ism);
}

function renderDetail(v) {
  const isHV = v.engine === 'hyperv';
  document.getElementById('d-ism').textContent = v.ism;

  const engBadge = document.getElementById('d-engine-badge');
  engBadge.textContent = isHV ? '⚡ HYPER-V NATIF (0% QEMU)' : '🔧 QEMU TURBO (OPTION)';
  engBadge.className = 'eng-tag ' + (isHV ? 'tag-hv' : 'tag-qm');

  const badge = document.getElementById('d-badge');
  badge.textContent = v.etat;
  badge.className = 'badge ' + v.etat_code;

  document.getElementById('d-meta').textContent = isHV
    ? `OS: ${v.type_os.toUpperCase()} · Gen ${v.generation || 2} · Switch: ${v.switch_name || 'Aucun'}`
    : `OS: ${v.type_os.toUpperCase()} · VGA: ${v.carte_graph || 'std'} · QMP: 127.0.0.1:${v.port_qmp}`;

  document.getElementById('btn-hv-screen').classList.toggle('hidden', !isHV);
  document.getElementById('btn-clone-vm').classList.toggle('hidden', isHV);
  document.getElementById('btn-eject-iso').classList.toggle('hidden', !v.iso);

  document.getElementById('o-mokh').textContent = isHV && v.etat_code === 'running'
    ? `${v.mokh} vCPU (${v.cpu_usage}%)` : `${v.mokh} vCPU`;
  const cpuWrap = document.getElementById('o-cpu-bar-wrap');
  if (isHV && v.etat_code === 'running') {
    cpuWrap.classList.remove('hidden');
    document.getElementById('o-cpu-bar').style.width = `${Math.min(100, v.cpu_usage)}%`;
  } else {
    cpuWrap.classList.add('hidden');
  }

  document.getElementById('o-dhakra').textContent = `${v.dhakra_mb} Mo`;
  document.getElementById('o-ram-live').textContent = isHV && v.ram_assigned_mb > 0 ? `Allouée: ${v.ram_assigned_mb} Mo` : '';
  document.getElementById('o-disque').textContent = `${v.disque_gb} Go (${v.disque_reel})`;
  document.getElementById('o-mode').textContent = isHV ? 'Type 1 Natif' : (v.mode_turbo ? '⚡ Turbo' : 'Standard');
  document.getElementById('o-uptime').textContent = isHV && v.etat_code === 'running' ? `Uptime: ${v.uptime}` : '';

  const rows = [
    ['Moteur', isHV ? 'Hyper-V Natif Windows (0% QEMU)' : 'QEMU (Option)'],
    ['Disque virtuel', v.disque_path],
    ['Image ISO', v.iso || 'Aucune ISO (Boot direct sur disque)'],
    ['Réseau', isHV ? (v.switch_name || 'Bila Réseau') : (v.reseau || 'nat')],
    ['Affichage', v.affichage || '—'],
    ['Sécurité / Accel', isHV ? `Gen${v.generation || 2} · SecureBoot: ${v.secure_boot ? 'ON' : 'OFF'}` : (v.accel || 'auto')],
    ['Notes', v.notes || '—']
  ];
  document.getElementById('o-details').innerHTML = rows
    .map(([k, val]) => `<div class="kv-key">${esc(k)}</div><div class="kv-val">${esc(val)}</div>`).join('');

  document.getElementById('snap-hint').textContent = isHV
    ? 'Hyper-V supporte les Checkpoints même à chaud (VM en cours d\'exécution) !'
    : 'Pour QEMU QCOW2, arrête la VM avant de créer ou restaurer une taswira.';
}

function fillSettingsForm(v) {
  const isHV = v.engine === 'hyperv';
  document.getElementById('settings-hv-only').classList.toggle('hidden', !isHV);
  document.getElementById('settings-qemu-only').classList.toggle('hidden', isHV);

  document.getElementById('s-mokh').value = v.mokh;
  document.getElementById('s-dhakra').value = v.dhakra_mb;
  document.getElementById('s-iso').value = v.iso || '';
  document.getElementById('s-reseau').value = v.reseau || 'nat';
  document.getElementById('s-notes').value = v.notes || '';
  document.getElementById('s-secureboot').checked = !!v.secure_boot;

  if (!isHV) {
    document.getElementById('s-os').value = v.type_os || 'linux';
    document.getElementById('s-vga').value = v.carte_graph || 'std';
    document.getElementById('s-affichage').value = v.affichage || 'fenetre';
    document.getElementById('s-accel').value = v.accel || 'auto';
    document.getElementById('s-ports').value = v.ports || '';
    document.getElementById('s-partage').value = v.dossier_partage || '';
    document.getElementById('s-turbo').checked = !!v.mode_turbo;
    document.getElementById('s-audio').checked = !!v.audio;
  }
}

// Actions VM
document.querySelectorAll('.toolbar button[data-action]').forEach(btn => {
  btn.addEventListener('click', async () => {
    if (!selectedName) return;
    const cmd = btn.getAttribute('data-action');
    try {
      await api(`/api/vms/action?cmd=${encodeURIComponent(cmd)}&ism=${encodeURIComponent(selectedName)}`, { method: 'POST' });
      showToast(`[MREIGUEL] Action '${cmd}' exécutée sur '${selectedName}'.`);
      setTimeout(() => { refreshVMs(); loadLogs(selectedName); }, 700);
    } catch (err) { showToast(err.message, true); }
  });
});

document.getElementById('btn-eject-iso').addEventListener('click', async () => {
  if (!selectedName) return;
  try {
    await api('/api/vms/eject?ism=' + encodeURIComponent(selectedName), { method: 'POST' });
    showToast(`[MREIGUEL] ISO éjectée de '${selectedName}' — démarrage remis sur disque dur !`);
    await refreshVMs();
  } catch (err) { showToast(err.message, true); }
});

document.getElementById('form-settings').addEventListener('submit', async (e) => {
  e.preventDefault();
  if (!selectedName) return;
  const v = vms.find(x => x.ism === selectedName);
  const payload = {
    ism: selectedName,
    engine: v ? v.engine : 'hyperv',
    mokh: parseInt(document.getElementById('s-mokh').value, 10),
    dhakra_mb: parseInt(document.getElementById('s-dhakra').value, 10),
    iso: document.getElementById('s-iso').value.trim(),
    reseau: document.getElementById('s-reseau').value,
    notes: document.getElementById('s-notes').value.trim(),
    secure_boot: document.getElementById('s-secureboot').checked,
    type_os: document.getElementById('s-os').value,
    carte_graph: document.getElementById('s-vga').value,
    affichage: document.getElementById('s-affichage').value,
    accel: document.getElementById('s-accel').value,
    ports: document.getElementById('s-ports').value.trim(),
    dossier_partage: document.getElementById('s-partage').value.trim(),
    mode_turbo: document.getElementById('s-turbo').checked,
    audio: document.getElementById('s-audio').checked
  };
  try {
    await api('/api/vms/update', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(payload) });
    showToast('[MREIGUEL] Paramètres enregistrés.');
    await refreshVMs();
  } catch (err) { showToast(err.message, true); }
});

// Snapshots & Logs
async function loadSnapshots(ism) {
  const tbody = document.getElementById('snap-tbody');
  try {
    const snaps = await api('/api/snapshots?ism=' + encodeURIComponent(ism));
    if (!snaps || snaps.length === 0) {
      tbody.innerHTML = '<tr><td colspan="5" class="muted">Ma famma 7atta taswira lel VM hedhi.</td></tr>';
      return;
    }
    tbody.innerHTML = '';
    snaps.forEach(s => {
      const tr = document.createElement('tr');
      tr.innerHTML = `<td>${esc(s.id)}</td><td><strong>${esc(s.tag)}</strong></td><td>${esc(s.taille)}</td><td>${esc(s.date)}</td><td><button class="btn btn-glass btn-snap-restore">Rja3</button> <button class="btn btn-danger btn-snap-del">Fassakh</button></td>`;
      tr.querySelector('.btn-snap-restore').addEventListener('click', () => snapAction('restore', s.tag));
      tr.querySelector('.btn-snap-del').addEventListener('click', () => snapAction('delete', s.tag));
      tbody.appendChild(tr);
    });
  } catch (err) { tbody.innerHTML = `<tr><td colspan="5" class="muted">${esc(err.message)}</td></tr>`; }
}

async function snapAction(action, tag) {
  if (!selectedName) return;
  try {
    await api('/api/snapshots', {
      method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ ism: selectedName, action, tag })
    });
    showToast(`[MREIGUEL] Taswira '${tag}' (${action}) t3addet.`);
    loadSnapshots(selectedName);
  } catch (err) { showToast(err.message, true); }
}

document.getElementById('btn-create-snap').addEventListener('click', () => {
  const tag = document.getElementById('snap-tag').value.trim();
  if (!tag) { showToast('A3ti ism lel taswira 9bal !', true); return; }
  snapAction('create', tag).then(() => { document.getElementById('snap-tag').value = ''; });
});

async function loadLogs(ism) {
  try {
    const res = await api('/api/logs?ism=' + encodeURIComponent(ism));
    document.getElementById('logs-box').textContent = res.logs || '';
  } catch (err) { document.getElementById('logs-box').textContent = err.message; }
}

document.getElementById('btn-resize-disk').addEventListener('click', async () => {
  if (!selectedName) return;
  const val = prompt(`9addech t7eb tzid men Go lel disque mta3 '${selectedName}' ?`, '10');
  if (!val) return;
  try {
    await api('/api/vms/resize', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ ism: selectedName, extra_gb: parseInt(val, 10) }) });
    showToast(`[MREIGUEL] Disque agrandi de +${val} Go.`);
    refreshVMs();
  } catch (err) { showToast(err.message, true); }
});

document.getElementById('btn-clone-vm').addEventListener('click', async () => {
  if (!selectedName) return;
  const cible = prompt('Ism el VM el jdida :', selectedName + '-copie');
  if (!cible) return;
  try {
    await api('/api/vms/clone', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ source: selectedName, cible: cible.trim() }) });
    showToast(`[MREIGUEL] VM '${cible}' clonée.`);
    refreshVMs();
  } catch (err) { showToast(err.message, true); }
});

document.getElementById('btn-delete-vm').addEventListener('click', async () => {
  if (!selectedName) return;
  if (!confirm(`Met2aked t7eb tfassakh '${selectedName}' ?`)) return;
  try {
    await api(`/api/vms/action?cmd=fassakh&ism=${encodeURIComponent(selectedName)}`, { method: 'POST' });
    showToast(`[MREIGUEL] VM '${selectedName}' supprimée.`);
    selectedName = null;
    setView('dashboard');
    refreshVMs();
  } catch (err) { showToast(err.message, true); }
});

// Tabs
document.querySelectorAll('.tab').forEach(tab => {
  tab.addEventListener('click', () => {
    const name = tab.getAttribute('data-tab');
    document.querySelectorAll('.tab').forEach(t => t.classList.toggle('active', t === tab));
    document.querySelectorAll('.tab-panel').forEach(p => p.classList.toggle('active', p.id === 'tab-' + name));
    if (name === 'logs' && selectedName) loadLogs(selectedName);
    if (name === 'snapshots' && selectedName) loadSnapshots(selectedName);
  });
});

// Create Modal + Engine Selector + OS Presets
function openCreateModal() {
  document.getElementById('modal-create').classList.remove('hidden');
  document.getElementById('c-ism').focus();
}
function closeCreateModal() { document.getElementById('modal-create').classList.add('hidden'); }

document.getElementById('btn-open-create').addEventListener('click', openCreateModal);
document.getElementById('btn-hero-create').addEventListener('click', openCreateModal);
document.getElementById('btn-close-modal').addEventListener('click', closeCreateModal);
document.getElementById('btn-cancel-modal').addEventListener('click', closeCreateModal);

function updateEngineChoiceUI() {
  const val = document.querySelector('input[name="c-engine"]:checked').value;
  document.getElementById('choice-hv').classList.toggle('selected', val === 'hyperv');
  document.getElementById('choice-qm').classList.toggle('selected', val === 'qemu');
  document.getElementById('create-qemu-extras').classList.toggle('hidden', val !== 'qemu');
}
document.querySelectorAll('input[name="c-engine"]').forEach(r => r.addEventListener('change', updateEngineChoiceUI));

const presets = {
  zorin:  { os: 'linux',   mokh: 4, ram: 4096, disk: 35 },
  win11:  { os: 'windows', mokh: 4, ram: 6144, disk: 60 },
  server: { os: 'linux',   mokh: 2, ram: 2048, disk: 25 },
  autre:  { os: 'autre',   mokh: 2, ram: 2048, disk: 20 }
};
document.querySelectorAll('.preset-btn').forEach(btn => {
  btn.addEventListener('click', () => {
    document.querySelectorAll('.preset-btn').forEach(b => b.classList.toggle('active', b === btn));
    const p = presets[btn.getAttribute('data-preset')];
    if (!p) return;
    document.getElementById('c-os').value = p.os;
    document.getElementById('c-mokh').value = p.mokh;
    document.getElementById('c-dhakra').value = p.ram;
    document.getElementById('c-disque').value = p.disk;
  });
});

document.getElementById('form-create').addEventListener('submit', async (e) => {
  e.preventDefault();
  const engine = document.querySelector('input[name="c-engine"]:checked').value;
  const payload = {
    engine,
    ism: document.getElementById('c-ism').value.trim(),
    type_os: document.getElementById('c-os').value,
    mokh: parseInt(document.getElementById('c-mokh').value, 10),
    dhakra_mb: parseInt(document.getElementById('c-dhakra').value, 10),
    disque_gb: parseInt(document.getElementById('c-disque').value, 10),
    reseau: document.getElementById('c-reseau').value,
    iso: document.getElementById('c-iso').value.trim(),
    affichage: document.getElementById('c-affichage').value,
    ports: document.getElementById('c-ports').value.trim(),
    carte_graph: 'std',
    mode_turbo: true,
    accel: 'auto'
  };
  try {
    await api('/api/vms/create', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(payload) });
    closeCreateModal();
    document.getElementById('form-create').reset();
    updateEngineChoiceUI();
    showToast(`[MREIGUEL] VM '${payload.ism}' créée sur ${engine === 'hyperv' ? 'Hyper-V Natif' : 'QEMU Option'} !`);
    selectedName = payload.ism;
    await refreshVMs();
    selectVM(payload.ism);
  } catch (err) { showToast(err.message, true); }
});

// TunCore Silicium Lab
async function openNativeView() {
  selectedName = null;
  renderSidebar();
  setView('native');
  try {
    const [cap, a] = await Promise.all([api('/api/native/cap'), api('/api/native/linux/assets')]);
    const badge = document.getElementById('n-badge');
    badge.textContent = cap.supported ? 'WHPX Actif' : 'WHPX Inactif';
    badge.className = 'badge ' + (cap.supported ? 'running' : 'paused');
    document.getElementById('n-cap-msg').textContent = cap.message;

    const ab = document.getElementById('nl-assets-badge');
    if (a.kernel_ready && a.initramfs_ready) {
      ab.textContent = `Prêt (${a.kernel_size_mb.toFixed(1)} + ${a.initramfs_size_mb.toFixed(1)} Mo)`;
      ab.className = 'badge running';
      if (!document.getElementById('nl-kernel').value) document.getElementById('nl-kernel').value = a.kernel_path;
      if (!document.getElementById('nl-initrd').value) document.getElementById('nl-initrd').value = a.initramfs_path;
    } else {
      ab.textContent = 'Non téléchargé';
      ab.className = 'badge paused';
    }
    if (!document.getElementById('nl-cmdline').value) document.getElementById('nl-cmdline').value = a.default_cmdline;
  } catch (err) { showToast(err.message, true); }
}
document.getElementById('btn-open-native').addEventListener('click', openNativeView);
document.getElementById('btn-hero-native').addEventListener('click', openNativeView);

async function pollLinuxStatus() {
  try {
    const st = await api('/api/native/linux/status');
    const b = document.getElementById('nl-run-badge');
    b.textContent = st.running ? 'Ye5dem (0% QEMU)' : 'We9ef';
    b.className = 'badge ' + (st.running ? 'running' : 'stopped');
    if (st.running || st.exit_count > 0) {
      document.getElementById('nl-stats').textContent = `RAM: ${st.memory_mb} Mo · VM-Exits: ${st.exit_count} · Uptime: ${st.uptime_sec.toFixed(1)} s`;
    }
    if (st.output && st.output.length !== lastConsoleLen) {
      const box = document.getElementById('nl-console');
      box.textContent = st.output;
      box.scrollTop = box.scrollHeight;
      lastConsoleLen = st.output.length;
    }
  } catch (_) {}
}
function startLinuxPolling() { if (!linuxPollTimer) { pollLinuxStatus(); linuxPollTimer = setInterval(pollLinuxStatus, 250); } }
function stopLinuxPolling() { if (linuxPollTimer) { clearInterval(linuxPollTimer); linuxPollTimer = null; } }

document.getElementById('btn-dl-alpine').addEventListener('click', async () => {
  const btn = document.getElementById('btn-dl-alpine');
  btn.disabled = true; btn.textContent = '⏳ Téléchargement (~15 Mo)...';
  try {
    const a = await api('/api/native/linux/download', { method: 'POST' });
    document.getElementById('nl-kernel').value = a.kernel_path;
    document.getElementById('nl-initrd').value = a.initramfs_path;
    openNativeView();
    showToast('[MREIGUEL] Alpine Linux prêt !');
  } catch (err) { showToast(err.message, true); }
  finally { btn.disabled = false; btn.textContent = '⬇ Télécharger Alpine Linux (vmlinuz + initramfs)'; }
});

document.getElementById('btn-start-linux').addEventListener('click', async () => {
  lastConsoleLen = -1;
  try {
    await api('/api/native/linux/start', {
      method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        kernel_path: document.getElementById('nl-kernel').value.trim(),
        initramfs_path: document.getElementById('nl-initrd').value.trim(),
        memory_mb: parseInt(document.getElementById('nl-ram').value, 10) || 256,
        cmdline: document.getElementById('nl-cmdline').value.trim(),
        inject_shell: document.getElementById('nl-inject').checked
      })
    });
    showToast('[MREIGUEL] Linux démarré sur TunCore WHPX !');
    startLinuxPolling();
  } catch (err) { showToast(err.message, true); }
});

document.getElementById('btn-stop-linux').addEventListener('click', async () => {
  try { await api('/api/native/linux/stop', { method: 'POST' }); showToast('[STOP] Arrêté.'); pollLinuxStatus(); }
  catch (err) { showToast(err.message, true); }
});

document.getElementById('form-linux-cmd').addEventListener('submit', async (e) => {
  e.preventDefault();
  const inp = document.getElementById('nl-input');
  const txt = inp.value; inp.value = '';
  try { await api('/api/native/linux/input', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ text: txt + '\n' }) }); }
  catch (err) { showToast(err.message, true); }
});

document.getElementById('btn-run-native').addEventListener('click', async () => {
  const btn = document.getElementById('btn-run-native');
  btn.disabled = true; btn.textContent = '⏳ Exécution sur silicium...';
  try {
    const r = await api('/api/native/run', {
      method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        iterations: parseInt(document.getElementById('n-cycles').value, 10) || 10000000,
        bin_path: document.getElementById('n-bin').value.trim()
      })
    });
    document.getElementById('n-results').classList.remove('hidden');
    document.getElementById('nr-time').textContent = `${r.elapsed_ms.toFixed(2)} ms`;
    document.getElementById('nr-mips').textContent = r.throughput_mips ? `${r.throughput_mips.toFixed(1)} MIPS` : 'N/A';
    document.getElementById('nr-exits').textContent = String(r.exit_count);
    document.getElementById('nr-rax').textContent = String(r.result_rax);
    document.getElementById('nr-serial').textContent = r.serial_output || '';
    showToast(`[MREIGUEL] Benchmark silicium : ${r.throughput_mips.toFixed(1)} MIPS !`);
  } catch (err) { showToast(err.message, true); }
  finally { btn.disabled = false; btn.textContent = '⚡ Lancer Benchmark Silicium'; }
});

document.getElementById('btn-refresh').addEventListener('click', () => { refreshVMs(); loadDiagnostic(false); });
document.getElementById('btn-reload-logs').addEventListener('click', () => selectedName && loadLogs(selectedName));
document.getElementById('btn-diag').addEventListener('click', () => loadDiagnostic(true));
document.getElementById('btn-close-diag').addEventListener('click', () => document.getElementById('modal-diag').classList.add('hidden'));

loadDiagnostic(false);
refreshVMs();
setInterval(refreshVMs, 4000);

// --- Mode Application Desktop Portable & Cycle de Vie ---
async function initDesktopApp() {
  try {
    const info = await api('/api/app/info');
    const pAdmin = document.getElementById('pill-admin');
    const pPort = document.getElementById('pill-portable');
    const pPath = document.getElementById('portable-path');

    if (info.is_admin) {
      pAdmin.textContent = '🛡 Admin UAC';
      pAdmin.className = 'meta-chip';
    } else {
      pAdmin.textContent = '⚠ Standard';
      pAdmin.className = 'meta-chip warn';
    }
    pPort.textContent = info.is_portable ? '📦 Portable' : '🏠 Profil PC';
    pPath.textContent = info.data_dir || '';
    pPath.title = 'Dossier données : ' + (info.data_dir || '');
  } catch (_) {}
}

document.getElementById('btn-quit-app').addEventListener('click', async () => {
  if (!confirm('Fermer TunBox Studio ? (Les VMs en cours continuent de tourner normalement)')) return;
  try {
    await fetch('/api/app/quit?immediate=1', { method: 'POST' });
  } catch (_) {}
  window.close();
});

initDesktopApp();
