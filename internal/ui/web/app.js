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
  const raw = await res.text();
  let data = {};
  if (raw) {
    try { data = JSON.parse(raw); } catch (_) { data = { error: raw.slice(0, 180) }; }
  }
  if (!res.ok) throw new Error(data.error || ('Erreur HTTP ' + res.status));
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
  if (mode !== 'vm') disconnectVMScreen();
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
        ['Dossier Données Portable', (desktopAppInfo && desktopAppInfo.data_dir) ? desktopAppInfo.data_dir : d.dossier_vms]
      ].map(([k, v]) => `<div class="kv-key">${esc(k)}</div><div class="kv-val">${esc(v)}</div>`).join('');
      document.getElementById('modal-diag').classList.remove('hidden');
    }
  } catch (err) {
    if (openModal) showToast(err.message, true);
  }
}

let vmsLoadedOnce = false;
async function refreshVMs() {
  try {
    const list = await api('/api/vms');
    vms = Array.isArray(list) ? list : [];
    vmsLoadedOnce = true;
    renderSidebar();
    updateDashboardKPIs();
    if (viewMode === 'vm' && selectedName) {
      const found = vms.find(v => v.ism === selectedName);
      if (found) { renderDetail(found); syncVMScreen(found); }
      else { selectedName = null; setView('dashboard'); }
    }
  } catch (err) {
    if (!vmsLoadedOnce) {
      const listEl = document.getElementById('vm-list');
      if (listEl) listEl.innerHTML = `<div class="empty-side">⚠ ${esc(err.message || 'Erreur scan VMs')}</div>`;
    }
  }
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
  syncVMScreen(v);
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
    ? `OS: ${v.type_os.toUpperCase()} · Gen ${v.generation || 2} · Réseau: ${formatNetSummary(v)}`
    : `OS: ${v.type_os.toUpperCase()} · VGA: ${v.carte_graph || 'std'} · QMP: 127.0.0.1:${v.port_qmp}`;

  document.getElementById('btn-hv-screen').classList.toggle('hidden', !isHV);
  document.getElementById('btn-clone-vm').classList.remove('hidden');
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
    ['Réseau (El 5it)', formatNetSummary(v)],
    ['Affichage', isHV ? ('Écran Intégré TunBox (' + (v.resolution || '1280x720') + ')') : (v.affichage || 'integre')],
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
  document.getElementById('s-resolution').value = v.resolution || '1280x720';
  document.getElementById('s-vlan').value = v.vlan_id || 0;
  document.getElementById('s-mac').value = formatMACDisplay(v.mac_address || '');
  document.getElementById('s-mac-spoof').checked = !!v.mac_spoofing;

  populateNetworkDropdowns(v.switch_name || '', v.phys_adapter || '');
  updateSettingsNetVisibility(isHV);

  if (!isHV) {
    document.getElementById('s-os').value = v.type_os || 'linux';
    document.getElementById('s-vga').value = v.carte_graph || 'std';
    document.getElementById('s-affichage').value = v.affichage || 'integre';
    document.getElementById('s-accel').value = v.accel || 'auto';
    document.getElementById('s-ports').value = v.ports || '';
    document.getElementById('s-partage').value = v.dossier_partage || '';
    document.getElementById('s-turbo').checked = !!v.mode_turbo;
    document.getElementById('s-audio').checked = !!v.audio;
  }
}

async function runVMAction(cmd, triggerBtn) {
  if (!selectedName) {
    showToast('Choisis une VM dans la liste d\'abord.', true);
    return;
  }
  const targetVM = selectedName;
  if (triggerBtn) triggerBtn.disabled = true;
  if (cmd === 'khaddem') {
    showToast(`⏳ Démarrage de '${targetVM}' en cours...`);
  }
  try {
    await api(`/api/vms/action?cmd=${encodeURIComponent(cmd)}&ism=${encodeURIComponent(targetVM)}`, { method: 'POST' });
    showToast(`[MRIGUEL] Action '${cmd}' exécutée sur '${targetVM}'.`);
    if (cmd === 'khaddem') { activateTab('screen'); }
    setTimeout(() => { refreshVMs(); loadLogs(targetVM); }, 700);
  } catch (err) {
    showToast('❌ ' + (err && err.message ? err.message : 'Erreur action VM'), true);
    loadLogs(targetVM);
  } finally {
    if (triggerBtn) triggerBtn.disabled = false;
  }
}

// Actions VM
document.querySelectorAll('button[data-action]').forEach(btn => {
  btn.addEventListener('click', () => {
    const cmd = btn.getAttribute('data-action');
    runVMAction(cmd, btn);
  });
});

document.getElementById('btn-eject-iso').addEventListener('click', async () => {
  if (!selectedName) return;
  try {
    await api('/api/vms/eject?ism=' + encodeURIComponent(selectedName), { method: 'POST' });
    showToast(`[MRIGUEL] ISO éjectée de '${selectedName}' — démarrage remis sur disque dur !`);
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
    switch_name: document.getElementById('s-switch').value,
    phys_adapter: document.getElementById('s-adapter').value,
    vlan_id: parseInt(document.getElementById('s-vlan').value, 10) || 0,
    mac_address: document.getElementById('s-mac').value.trim(),
    mac_spoofing: document.getElementById('s-mac-spoof').checked,
    resolution: document.getElementById('s-resolution').value,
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
    showToast('[MRIGUEL] Paramètres enregistrés.');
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
      tr.innerHTML = `<td>${esc(s.id)}</td><td><strong>${esc(s.tag)}</strong></td><td>${esc(s.taille)}</td><td>${esc(s.date)}</td><td><button class="btn btn-glass btn-snap-restore">Rajja3</button> <button class="btn btn-danger btn-snap-del">Fassa5</button></td>`;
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
    showToast(`[MRIGUEL] Taswira '${tag}' (${action}) t3addet.`);
    loadSnapshots(selectedName);
  } catch (err) { showToast(err.message, true); }
}

document.getElementById('btn-create-snap').addEventListener('click', () => {
  const tag = document.getElementById('snap-tag').value.trim();
  if (!tag) { showToast('A3ti ism lel taswira 9bal !', true); return; }
  snapAction('create', tag).then(() => { document.getElementById('snap-tag').value = ''; });
});

function scrollLogsToBottom() {
  const box = document.getElementById('logs-box');
  if (!box) return;
  box.scrollTop = box.scrollHeight;
  requestAnimationFrame(() => { box.scrollTop = box.scrollHeight; });
}

async function loadLogs(ism) {
  try {
    const res = await api('/api/logs?ism=' + encodeURIComponent(ism));
    document.getElementById('logs-box').textContent = res.logs || '';
    scrollLogsToBottom();
  } catch (err) {
    document.getElementById('logs-box').textContent = err.message;
    scrollLogsToBottom();
  }
}

document.getElementById('btn-resize-disk').addEventListener('click', async () => {
  if (!selectedName) return;
  const val = prompt(`9addech t7eb tzid men Go lel disque mta3 '${selectedName}' ?`, '10');
  if (!val) return;
  try {
    await api('/api/vms/resize', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ ism: selectedName, extra_gb: parseInt(val, 10) }) });
    showToast(`[MRIGUEL] Disque agrandi de +${val} Go.`);
    refreshVMs();
  } catch (err) { showToast(err.message, true); }
});

document.getElementById('btn-clone-vm').addEventListener('click', async () => {
  if (!selectedName) return;
  const cible = prompt('Ism el copie el jdida :', selectedName + '-copie');
  if (!cible) return;
  try {
    await api('/api/vms/clone', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ source: selectedName, cible: cible.trim() }) });
    showToast(`[MRIGUEL] VM '${cible}' clonée.`);
    refreshVMs();
  } catch (err) { showToast(err.message, true); }
});

document.getElementById('btn-delete-vm').addEventListener('click', async () => {
  if (!selectedName) return;
  if (!confirm(`Met2akked t7eb tfassa5 '${selectedName}' ?`)) return;
  try {
    await api(`/api/vms/action?cmd=fassakh&ism=${encodeURIComponent(selectedName)}`, { method: 'POST' });
    showToast(`[MRIGUEL] VM '${selectedName}' supprimée.`);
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
    if (name === 'logs' && selectedName) { loadLogs(selectedName); setTimeout(scrollLogsToBottom, 50); }
    if (name === 'snapshots' && selectedName) loadSnapshots(selectedName);
    if (name === 'share') refreshTunShare();
    if (name === 'screen' && selectedName) { const cur = vms.find(x => x.ism === selectedName); if (cur) syncVMScreen(cur, true); }
    else disconnectVMScreen();
  });
});

// Create Modal + Engine Selector + OS Presets
function openCreateModal() {
  document.getElementById('modal-create').classList.remove('hidden');
  loadNetworkInfo().then(() => updateCreateNetVisibility());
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
  zorin:   { os: 'linux',   mokh: 4, ram: 4096, disk: 35, reseau: 'nat' },
  win11:   { os: 'windows', mokh: 4, ram: 6144, disk: 60, reseau: 'nat' },
  server:  { os: 'linux',   mokh: 2, ram: 2048, disk: 25, reseau: 'nat' },
  sandbox: { os: 'linux',   mokh: 2, ram: 4096, disk: 30, reseau: 'aucun' },
  autre:   { os: 'autre',   mokh: 2, ram: 2048, disk: 20, reseau: 'nat' }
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
    document.getElementById('c-reseau').value = p.reseau || 'nat';
    updateCreateNetVisibility();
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
    phys_adapter: document.getElementById('c-adapter').value,
    resolution: document.getElementById('c-resolution').value,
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
    showToast(`[MRIGUEL] VM '${payload.ism}' créée sur ${engine === 'hyperv' ? 'Hyper-V Natif' : 'QEMU Option'} !`);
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
    b.textContent = st.running ? 'Te5dem (0% QEMU)' : 'We9fa';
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
    showToast('[MRIGUEL] Alpine Linux prêt !');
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
    showToast('[MRIGUEL] Linux démarré sur TunCore WHPX !');
    startLinuxPolling();
    if (!nlFbActive) document.getElementById('btn-nl-fb-toggle').click();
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
    showToast(`[MRIGUEL] Benchmark silicium : ${r.throughput_mips.toFixed(1)} MIPS !`);
  } catch (err) { showToast(err.message, true); }
  finally { btn.disabled = false; btn.textContent = '⚡ Lancer Benchmark Silicium'; }
});

document.getElementById('btn-refresh').addEventListener('click', () => { refreshVMs(); loadDiagnostic(false); });
document.getElementById('btn-reload-logs').addEventListener('click', () => selectedName && loadLogs(selectedName));
document.getElementById('btn-diag').addEventListener('click', () => loadDiagnostic(true));
document.getElementById('btn-close-diag').addEventListener('click', () => document.getElementById('modal-diag').classList.add('hidden'));

loadDiagnostic(false);
refreshVMs();
let isRefreshingVMs = false;
setInterval(() => {
  if (isRefreshingVMs) return;
  isRefreshingVMs = true;
  refreshVMs().finally(() => { isRefreshingVMs = false; });
}, 6000);

// --- Mode Application Desktop Portable & Cycle de Vie ---
let desktopAppInfo = null;
async function initDesktopApp() {
  try {
    const info = await api('/api/app/info');
    desktopAppInfo = info;
    const pAdmin = document.getElementById('pill-admin');
    const pPort = document.getElementById('pill-portable');

    if (info.is_admin) {
      pAdmin.textContent = '🛡 Admin UAC';
      pAdmin.className = 'meta-chip';
    } else {
      pAdmin.textContent = '⚠ Standard';
      pAdmin.className = 'meta-chip warn';
    }
    pPort.textContent = info.is_portable ? '📦 Portable' : '🏠 Profil PC';
    pPort.title = info.data_dir ? ('Dossier données : ' + info.data_dir) : 'Mode Portable';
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

// --- Écran VM Intégré Live (Hyper-V WMI PS/2 + HID + QEMU RFB) ---
let activeScreenVM = null;
let screenConnected = false;
let lastMoveSentAt = 0;
let lastClientX = null;
let lastClientY = null;
let inputStatusTimer = null;

// Table complète KeyboardEvent.code -> Scancode matériel PS/2 Set-1 (AZERTY / QWERTY / Arabe / Linux / Win11)
// Valeur > 0xFF signifie préfixe étendu 0xE0 + octet bas (ex: 0xE048 = ArrowUp)
const CODE_TO_PS2 = {
  Escape: 0x01, Digit1: 0x02, Digit2: 0x03, Digit3: 0x04, Digit4: 0x05,
  Digit5: 0x06, Digit6: 0x07, Digit7: 0x08, Digit8: 0x09, Digit9: 0x0A,
  Digit0: 0x0B, Minus: 0x0C, Equal: 0x0D, Backspace: 0x0E, Tab: 0x0F,
  KeyQ: 0x10, KeyW: 0x11, KeyE: 0x12, KeyR: 0x13, KeyT: 0x14,
  KeyY: 0x15, KeyU: 0x16, KeyI: 0x17, KeyO: 0x18, KeyP: 0x19,
  BracketLeft: 0x1A, BracketRight: 0x1B, Enter: 0x1C, ControlLeft: 0x1D,
  KeyA: 0x1E, KeyS: 0x1F, KeyD: 0x20, KeyF: 0x21, KeyG: 0x22,
  KeyH: 0x23, KeyJ: 0x24, KeyK: 0x25, KeyL: 0x26, Semicolon: 0x27,
  Quote: 0x28, Backquote: 0x29, ShiftLeft: 0x2A, Backslash: 0x2B,
  KeyZ: 0x2C, KeyX: 0x2D, KeyC: 0x2E, KeyV: 0x2F, KeyB: 0x30,
  KeyN: 0x31, KeyM: 0x32, Comma: 0x33, Period: 0x34, Slash: 0x35,
  ShiftRight: 0x36, NumpadMultiply: 0x37, AltLeft: 0x38, Space: 0x39,
  CapsLock: 0x3A, F1: 0x3B, F2: 0x3C, F3: 0x3D, F4: 0x3E, F5: 0x3F,
  F6: 0x40, F7: 0x41, F8: 0x42, F9: 0x43, F10: 0x44, NumLock: 0x45,
  ScrollLock: 0x46, Numpad7: 0x47, Numpad8: 0x48, Numpad9: 0x49,
  NumpadSubtract: 0x4A, Numpad4: 0x4B, Numpad5: 0x4C, Numpad6: 0x4D,
  NumpadAdd: 0x4E, Numpad1: 0x4F, Numpad2: 0x50, Numpad3: 0x51,
  Numpad0: 0x52, NumpadDecimal: 0x53, IntlBackslash: 0x56,
  F11: 0x57, F12: 0x58,
  NumpadEnter: 0xE01C, ControlRight: 0xE01D, NumpadDivide: 0xE035,
  AltRight: 0xE038, Home: 0xE047, ArrowUp: 0xE048, PageUp: 0xE049,
  ArrowLeft: 0xE04B, ArrowRight: 0xE04D, End: 0xE04F, ArrowDown: 0xE050,
  PageDown: 0xE051, Insert: 0xE052, Delete: 0xE053,
  MetaLeft: 0xE05B, MetaRight: 0xE05C, ContextMenu: 0xE05D
};

function codeToPS2Bytes(code, isRelease) {
  const sc = CODE_TO_PS2[code];
  if (!sc) return null;
  if (sc > 0xFF) {
    const low = sc & 0xFF;
    return [0xE0, isRelease ? (low | 0x80) : low];
  }
  return [isRelease ? (sc | 0x80) : sc];
}

function activateTab(tabName) {
  document.querySelectorAll('.tab').forEach(t => t.classList.toggle('active', t.getAttribute('data-tab') === tabName));
  document.querySelectorAll('.tab-panel').forEach(p => p.classList.toggle('active', p.id === 'tab-' + tabName));
}

function isScreenTabVisible() {
  const panel = document.getElementById('tab-screen');
  return viewMode === 'vm' && panel && panel.classList.contains('active');
}

function stopInputStatusPoll() {
  if (inputStatusTimer) {
    clearInterval(inputStatusTimer);
    inputStatusTimer = null;
  }
}

function startInputStatusPoll(ism) {
  stopInputStatusPoll();
  const check = async () => {
    if (!screenConnected || activeScreenVM !== ism) return;
    try {
      const st = await api('/api/vms/screen/status?ism=' + encodeURIComponent(ism));
      const pill = document.getElementById('scr-focus-pill');
      if (!pill) return;
      if (st.last_error) {
        pill.textContent = '⚠ Entrée : ' + st.last_error.slice(0, 38);
        pill.className = 'focus-pill err';
        return;
      }
      if (st.ready && st.keyboard_ok && st.mouse_ok) {
        if (document.activeElement === stage) {
          pill.textContent = st.absolute_mouse ? '🟢 Clavier & Souris Actifs' : '🟢 Clavier & Souris (Relatif)';
          pill.className = 'focus-pill active';
        } else {
          pill.textContent = '⚪ Prêt · Clique dans l\'écran';
          pill.className = 'focus-pill';
        }
      } else if (st.ready) {
        pill.textContent = `🟡 KBD:${st.keyboard_ok ? 'OK' : '—'} · Souris:${st.mouse_ok ? 'OK' : '—'}`;
        pill.className = 'focus-pill';
      }
    } catch (_) {}
  };
  setTimeout(check, 650);
  inputStatusTimer = setInterval(check, 3500);
}

function disconnectVMScreen() {
  stopInputStatusPoll();
  const img = document.getElementById('vm-screen-img');
  if (img && img.src) img.removeAttribute('src');
  if (img) img.classList.add('hidden');
  screenConnected = false;
  activeScreenVM = null;
  lastClientX = null;
  lastClientY = null;
  const st = document.getElementById('scr-status');
  if (st) { st.textContent = 'Déconnecté'; st.className = 'badge stopped'; }
}

function connectVMScreen(v, force = false) {
  if (!v) return;
  if (!force && screenConnected && activeScreenVM === v.ism) return;

  const img = document.getElementById('vm-screen-img');
  const ov = document.getElementById('vm-screen-overlay');
  const st = document.getElementById('scr-status');
  const qParts = (document.getElementById('scr-quality').value || '1280|15').split('|');
  const maxW = qParts[0] || '1280';
  const targetFPS = qParts[1] || '15';

  activeScreenVM = v.ism;
  screenConnected = true;
  st.textContent = 'Connexion au flux...';
  st.className = 'badge paused';
  ov.classList.remove('hidden');
  document.getElementById('scr-overlay-title').textContent = `Connexion à ${v.ism}...`;
  document.getElementById('scr-overlay-msg').textContent = 'Initialisation du flux vidéo intégré et du clavier/souris matériel...';
  document.getElementById('btn-scr-start').classList.add('hidden');

  img.onload = () => {
    if (activeScreenVM !== v.ism) return;
    img.classList.remove('hidden');
    ov.classList.add('hidden');
    st.textContent = v.engine === 'hyperv' ? 'Live · Hyper-V Intégré' : 'Live · QEMU Intégré';
    st.className = 'badge running';
    startInputStatusPoll(v.ism);
  };
  img.onerror = () => {
    if (activeScreenVM !== v.ism) return;
    st.textContent = 'Flux en attente';
    st.className = 'badge paused';
  };

  img.src = `/api/vms/screen/stream?ism=${encodeURIComponent(v.ism)}&w=${encodeURIComponent(maxW)}&fps=${encodeURIComponent(targetFPS)}&t=${Date.now()}`;
}

function syncVMScreen(v, force = false) {
  if (!isScreenTabVisible() || !v) return;
  const ov = document.getElementById('vm-screen-overlay');
  const startBtn = document.getElementById('btn-scr-start');

  if (v.etat_code !== 'running') {
    disconnectVMScreen();
    ov.classList.remove('hidden');
    document.getElementById('scr-overlay-title').textContent = `${v.ism} we9fa (arrêtée)`;
    document.getElementById('scr-overlay-msg').textContent = 'Clique sur « ▶ 5addem el VM » pour afficher l\'écran directement ici dans TunBox.';
    startBtn.classList.remove('hidden');
    return;
  }

  if (v.engine === 'qemu' && v.affichage === 'fenetre') {
    disconnectVMScreen();
    ov.classList.remove('hidden');
    document.getElementById('scr-overlay-title').textContent = 'VM QEMU en mode Fenêtre Externe';
    document.getElementById('scr-overlay-msg').textContent = 'Va dans Configuration → Affichage → « Écran Intégré dans TunBox » puis redémarre la VM.';
    startBtn.classList.add('hidden');
    return;
  }

  connectVMScreen(v, force);
}

function sendScreenInput(payload) {
  if (!selectedName || !screenConnected) return;
  fetch('/api/vms/screen/input?ism=' + encodeURIComponent(selectedName), {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(payload)
  }).catch(() => {});
}

function getNormalizedCoords(e) {
  const img = document.getElementById('vm-screen-img');
  const rect = img.getBoundingClientRect();
  if (!rect.width || !rect.height) return null;
  const nx = Math.max(0, Math.min(1, (e.clientX - rect.left) / rect.width));
  const ny = Math.max(0, Math.min(1, (e.clientY - rect.top) / rect.height));
  let dx = 0, dy = 0;
  if (typeof e.movementX === 'number' && (e.movementX !== 0 || e.movementY !== 0)) {
    dx = Math.round(e.movementX);
    dy = Math.round(e.movementY);
  } else if (lastClientX !== null && lastClientY !== null) {
    dx = Math.round(e.clientX - lastClientX);
    dy = Math.round(e.clientY - lastClientY);
  }
  lastClientX = e.clientX;
  lastClientY = e.clientY;
  return { nx, ny, dx, dy };
}

const stage = document.getElementById('vm-screen-stage');
const scrImg = document.getElementById('vm-screen-img');
const focusPill = document.getElementById('scr-focus-pill');

stage.addEventListener('focus', () => {
  focusPill.textContent = '🟢 Clavier & Souris Actifs';
  focusPill.className = 'focus-pill active';
});
stage.addEventListener('blur', () => {
  focusPill.textContent = '⚪ Clique dans l\'écran';
  focusPill.className = 'focus-pill';
});

let mouseDownInfo = null;

scrImg.addEventListener('mousemove', (e) => {
  const now = performance.now();
  if (now - lastMoveSentAt < 70) return; // ~14 Hz fluide sans saturer WMI
  lastMoveSentAt = now;
  const pos = getNormalizedCoords(e);
  if (pos) sendScreenInput({ type: 'move', nx: pos.nx, ny: pos.ny, dx: pos.dx, dy: pos.dy });
});

scrImg.addEventListener('mousedown', (e) => {
  e.preventDefault();
  stage.focus({ preventScroll: true });
  const pos = getNormalizedCoords(e);
  if (!pos) return;
  mouseDownInfo = { t: performance.now(), x: e.clientX, y: e.clientY, button: e.button, pos };
});

scrImg.addEventListener('mouseup', (e) => {
  e.preventDefault();
  const pos = getNormalizedCoords(e);
  if (!pos) return;
  const cur = vms.find(x => x.ism === selectedName);
  const isHV = cur && cur.engine === 'hyperv';
  if (isHV && mouseDownInfo && mouseDownInfo.button === e.button) {
    const dt = performance.now() - mouseDownInfo.t;
    const dist = Math.hypot(e.clientX - mouseDownInfo.x, e.clientY - mouseDownInfo.y);
    mouseDownInfo = null;
    if (dt < 260 && dist < 8) {
      sendScreenInput({ type: 'click', nx: pos.nx, ny: pos.ny, button: e.button });
      return;
    }
  }
  mouseDownInfo = null;
  sendScreenInput({ type: 'mousedown', nx: pos.nx, ny: pos.ny, dx: pos.dx, dy: pos.dy, button: e.button });
  setTimeout(() => {
    sendScreenInput({ type: 'mouseup', nx: pos.nx, ny: pos.ny, dx: pos.dx, dy: pos.dy, button: e.button });
  }, 20);
});

scrImg.addEventListener('contextmenu', (e) => e.preventDefault());

scrImg.addEventListener('wheel', (e) => {
  e.preventDefault();
  sendScreenInput({ type: 'wheel', delta_y: Math.round(e.deltaY) });
}, { passive: false });

stage.addEventListener('keydown', (e) => {
  if (!screenConnected) return;
  if (e.key === 'Escape' && document.fullscreenElement) return; // laisser Échap quitter le plein écran
  e.preventDefault();
  e.stopPropagation();

  const cur = vms.find(x => x.ism === selectedName);
  const isHV = cur && cur.engine === 'hyperv';
  if (isHV) {
    const sc = codeToPS2Bytes(e.code, false);
    if (sc) {
      sendScreenInput({ type: 'scancode', scancodes: sc, vk: e.keyCode || 0, key: e.key, code: e.code });
      return;
    }
  }
  sendScreenInput({ type: 'keydown', vk: e.keyCode || e.which || 0, key: e.key, code: e.code });
});

stage.addEventListener('keyup', (e) => {
  if (!screenConnected) return;
  e.preventDefault();
  e.stopPropagation();

  const cur = vms.find(x => x.ism === selectedName);
  const isHV = cur && cur.engine === 'hyperv';
  if (isHV) {
    const sc = codeToPS2Bytes(e.code, true);
    if (sc) {
      sendScreenInput({ type: 'scancode', scancodes: sc, vk: e.keyCode || 0, key: e.key, code: e.code });
      return;
    }
  }
  sendScreenInput({ type: 'keyup', vk: e.keyCode || e.which || 0, key: e.key, code: e.code });
});

// Raccourcis système (⊞ Win, Alt+Tab, Ctrl+Alt+T, Alt+F4, Ctrl+Alt+Suppr)
document.getElementById('scr-shortcut').addEventListener('change', (e) => {
  const val = e.target.value;
  e.target.value = '';
  e.target.blur();
  setTimeout(() => stage.focus({ preventScroll: true }), 40);
  if (!val || !screenConnected) return;
  const cur = vms.find(x => x.ism === selectedName);
  const isHV = cur && cur.engine === 'hyperv';

  if (val === 'cad') {
    sendScreenInput({ type: 'cad' });
    showToast('[⌨] Ctrl+Alt+Suppr envoyé.');
    return;
  }
  if (isHV) {
    const combos = {
      win:    [0xE0, 0x5B, 0xE0, 0xDB],
      alttab: [0x38, 0x0F, 0x8F, 0xB8],
      term:   [0x1D, 0x38, 0x14, 0x94, 0xB8, 0x9D],
      altf4:  [0x38, 0x3E, 0xBE, 0xB8]
    };
    if (combos[val]) {
      sendScreenInput({ type: 'scancode', scancodes: combos[val] });
      showToast(`[⌨] Raccourci '${val}' envoyé à la VM.`);
      stage.focus({ preventScroll: true });
    }
  } else {
    if (val === 'win') {
      sendScreenInput({ type: 'keydown', key: 'Meta', code: 'MetaLeft' });
      sendScreenInput({ type: 'keyup', key: 'Meta', code: 'MetaLeft' });
    } else if (val === 'alttab') {
      sendScreenInput({ type: 'keydown', key: 'Alt', code: 'AltLeft' });
      sendScreenInput({ type: 'keydown', key: 'Tab', code: 'Tab' });
      sendScreenInput({ type: 'keyup', key: 'Tab', code: 'Tab' });
      sendScreenInput({ type: 'keyup', key: 'Alt', code: 'AltLeft' });
    } else if (val === 'term') {
      sendScreenInput({ type: 'keydown', key: 'Control', code: 'ControlLeft' });
      sendScreenInput({ type: 'keydown', key: 'Alt', code: 'AltLeft' });
      sendScreenInput({ type: 'keydown', key: 't', code: 'KeyT' });
      sendScreenInput({ type: 'keyup', key: 't', code: 'KeyT' });
      sendScreenInput({ type: 'keyup', key: 'Alt', code: 'AltLeft' });
      sendScreenInput({ type: 'keyup', key: 'Control', code: 'ControlLeft' });
    } else if (val === 'altf4') {
      sendScreenInput({ type: 'keydown', key: 'Alt', code: 'AltLeft' });
      sendScreenInput({ type: 'keydown', key: 'F4', code: 'F4' });
      sendScreenInput({ type: 'keyup', key: 'F4', code: 'F4' });
      sendScreenInput({ type: 'keyup', key: 'Alt', code: 'AltLeft' });
    }
    showToast(`[⌨] Raccourci '${val}' envoyé.`);
  }
});

document.getElementById('btn-scr-reconnect').addEventListener('click', () => {
  const cur = vms.find(x => x.ism === selectedName);
  if (cur) syncVMScreen(cur, true);
});

document.getElementById('scr-quality').addEventListener('change', () => {
  const cur = vms.find(x => x.ism === selectedName);
  if (cur && cur.etat_code === 'running') connectVMScreen(cur, true);
});

document.getElementById('btn-scr-fs').addEventListener('click', () => {
  if (!document.fullscreenElement) {
    stage.requestFullscreen().then(() => stage.focus({ preventScroll: true })).catch(() => {});
  } else {
    document.exitFullscreen().catch(() => {});
  }
});

document.getElementById('btn-scr-shot').addEventListener('click', () => {
  if (!screenConnected || !scrImg.naturalWidth) {
    showToast('Aucun flux vidéo actif à capturer.', true);
    return;
  }
  const canvas = document.createElement('canvas');
  canvas.width = scrImg.naturalWidth;
  canvas.height = scrImg.naturalHeight;
  canvas.getContext('2d').drawImage(scrImg, 0, 0);
  const a = document.createElement('a');
  a.href = canvas.toDataURL('image/png');
  a.download = `${selectedName || 'tunbox-vm'}-capture.png`;
  a.click();
  showToast('[📸] Capture PNG enregistrée !');
});

document.getElementById('btn-scr-start').addEventListener('click', function () {
  runVMAction('khaddem', this);
});

document.getElementById('form-scr-text').addEventListener('submit', (e) => {
  e.preventDefault();
  const inp = document.getElementById('scr-text-input');
  const txt = inp.value;
  if (!txt) return;
  inp.value = '';
  sendScreenInput({ type: 'text', text: txt });
  showToast('[⌨] Texte envoyé dans la VM.');
  stage.focus({ preventScroll: true });
});

document.getElementById('btn-scr-text-enter').addEventListener('click', () => {
  const inp = document.getElementById('scr-text-input');
  const txt = inp.value;
  inp.value = '';
  sendScreenInput({ type: 'text_enter', text: txt });
  showToast('[↵] Commande exécutée dans la VM.');
  stage.focus({ preventScroll: true });
});

async function pasteWindowsClipboardToVM() {
  if (!selectedName) return;
  try {
    const res = await api('/api/clipboard/paste?ism=' + encodeURIComponent(selectedName), { method: 'POST' });
    showToast(`[📋] Presse-papiers Windows collé dans '${selectedName}' (${res.chars} car.) !`);
  } catch (err) {
    showToast(err.message, true);
  }
}

document.getElementById('btn-scr-paste').addEventListener('click', pasteWindowsClipboardToVM);
document.getElementById('btn-fs-paste').addEventListener('click', pasteWindowsClipboardToVM);
document.getElementById('btn-fs-cad').addEventListener('click', () => {
  sendScreenInput({ type: 'cad' });
  showToast('[⌨] Ctrl+Alt+Suppr envoyé.');
});
document.getElementById('btn-fs-exit').addEventListener('click', () => {
  if (document.fullscreenElement) document.exitFullscreen().catch(() => {});
});

// =====================================================================
// Suite Réseau Complète (VirtualBox / VMware) & Sélecteur Natif .ISO
// =====================================================================
let hostNetInfo = { switches: [], adapters: [] };

function formatNetSummary(v) {
  const mode = (v.reseau || 'nat').toLowerCase();
  const labels = {
    nat: 'NAT / Default Switch',
    bridged: 'Accès par Pont (Bridged)',
    hostonly: 'Privé Hôte (Host-Only)',
    internal: 'Interne (VM ↔ VM)',
    aucun: 'Blech Réseau (Sandbox)'
  };
  let out = labels[mode] || mode;
  if (v.switch_name && mode !== 'aucun') out += ` · ${v.switch_name}`;
  if (v.vlan_id > 0) out += ` · VLAN ${v.vlan_id}`;
  if (v.mac_address) out += ` · MAC ${formatMACDisplay(v.mac_address)}`;
  return out;
}

function formatMACDisplay(mac) {
  const clean = (mac || '').replace(/[^0-9A-Fa-f]/g, '').toUpperCase();
  if (clean.length !== 12) return mac || '';
  return clean.match(/.{1,2}/g).join(':');
}

function generateHyperVMAC() {
  const hex = () => Math.floor(Math.random() * 256).toString(16).padStart(2, '0').toUpperCase();
  return `00:15:5D:${hex()}:${hex()}:${hex()}`;
}

async function loadNetworkInfo() {
  try {
    hostNetInfo = await api('/api/network/info');
    populateNetworkDropdowns();
  } catch (_) {}
}

function populateNetworkDropdowns(selectedSwitch, selectedAdapter) {
  const adapters = (hostNetInfo && hostNetInfo.adapters) || [];
  const switches = (hostNetInfo && hostNetInfo.switches) || [];

  const adOpts = adapters.length
    ? adapters.map(a => `<option value="${esc(a.name)}">${esc(a.name)} (${esc(a.status)}) — ${esc(a.description)}</option>`).join('')
    : '<option value="">Aucune carte physique détectée</option>';

  const cAd = document.getElementById('c-adapter');
  const sAd = document.getElementById('s-adapter');
  if (cAd) cAd.innerHTML = adOpts;
  if (sAd) {
    sAd.innerHTML = adOpts;
    if (selectedAdapter) sAd.value = selectedAdapter;
  }

  const sSw = document.getElementById('s-switch');
  if (sSw) {
    const swOpts = ['<option value="">Automatique (recommandé)</option>']
      .concat(switches.map(sw => `<option value="${esc(sw.name)}">${esc(sw.name)} [${esc(sw.switch_type)}]</option>`));
    sSw.innerHTML = swOpts.join('');
    if (selectedSwitch) sSw.value = selectedSwitch;
  }
}

function updateCreateNetVisibility() {
  const mode = document.getElementById('c-reseau').value;
  const eng = document.querySelector('input[name="c-engine"]:checked').value;
  document.getElementById('c-adapter-wrap').classList.toggle('hidden', !(mode === 'bridged' && eng === 'hyperv'));
}

function updateSettingsNetVisibility(isHV) {
  const mode = document.getElementById('s-reseau').value;
  const hasNet = mode !== 'aucun';
  document.getElementById('s-adapter-wrap').classList.toggle('hidden', !(isHV && mode === 'bridged'));
  document.getElementById('s-switch-wrap').classList.toggle('hidden', !(isHV && hasNet));
  document.getElementById('s-vlan-wrap').classList.toggle('hidden', !(isHV && hasNet));
  document.getElementById('s-spoof-wrap').classList.toggle('hidden', !(isHV && hasNet));
}

document.getElementById('c-reseau').addEventListener('change', updateCreateNetVisibility);
document.querySelectorAll('input[name="c-engine"]').forEach(r => r.addEventListener('change', updateCreateNetVisibility));
document.getElementById('s-reseau').addEventListener('change', () => {
  const cur = vms.find(x => x.ism === selectedName);
  updateSettingsNetVisibility(!cur || cur.engine === 'hyperv');
});
document.getElementById('btn-refresh-net').addEventListener('click', async () => {
  await loadNetworkInfo();
  showToast('[🌐] Cartes réseau & switches scannés.');
});
document.getElementById('btn-gen-s-mac').addEventListener('click', () => {
  document.getElementById('s-mac').value = generateHyperVMAC();
});

async function pickISOInto(inputId) {
  try {
    const res = await api('/api/pick-iso', { method: 'POST' });
    if (res && res.path) {
      document.getElementById(inputId).value = res.path;
      showToast('[💿] Image ISO sélectionnée !');
    }
  } catch (err) {
    showToast(err.message, true);
  }
}
document.getElementById('btn-pick-c-iso').addEventListener('click', () => pickISOInto('c-iso'));
document.getElementById('btn-pick-s-iso').addEventListener('click', () => pickISOInto('s-iso'));

loadNetworkInfo();

// =====================================================================
// Live SVG Sparklines, Bouclier Sécurité/Sandbox, TunShare & i18n
// =====================================================================
const sparkHist = {};
function renderSparkPolyline(elId, values, maxVal) {
  const poly = document.getElementById(elId);
  if (!poly || !values.length) return;
  const n = values.length;
  const pts = values.map((val, idx) => {
    const x = n === 1 ? 120 : Math.round((idx / (n - 1)) * 120);
    const ratio = Math.max(0, Math.min(1, val / (maxVal || 100)));
    const y = Math.round(24 - ratio * 21);
    return `${x},${y}`;
  }).join(' ');
  poly.setAttribute('points', pts);
}

function updateSparklines(v) {
  if (!v) return;
  if (!sparkHist[v.ism]) sparkHist[v.ism] = { cpu: [], ram: [] };
  const h = sparkHist[v.ism];
  h.cpu.push(v.etat_code === 'running' ? (v.cpu_usage || 0) : 0);
  h.ram.push(v.etat_code === 'running' ? (v.ram_assigned_mb || v.dhakra_mb || 0) : 0);
  if (h.cpu.length > 24) h.cpu.shift();
  if (h.ram.length > 24) h.ram.shift();
  renderSparkPolyline('spark-cpu-line', h.cpu, 100);
  renderSparkPolyline('spark-ram-line', h.ram, Math.max(v.dhakra_mb || 1024, 512));
}

function updateSecurityUI(v) {
  const card = document.getElementById('security-sandbox-card');
  if (!card || !v) return;
  const isHV = v.engine === 'hyperv';
  card.classList.toggle('hidden', !isHV);
  if (!isHV) return;

  const isolated = v.reseau === 'aucun' || v.sandbox_mode;
  const badge = document.getElementById('sec-net-badge');
  const netBtn = document.getElementById('btn-sb-toggle-net');
  const nestedBtn = document.getElementById('btn-hv-nested');

  if (isolated) {
    badge.textContent = '🔒 Blech Réseau (Sandbox)';
    badge.className = 'badge paused';
    netBtn.textContent = '🌐 Rétablir Internet (Default Switch)';
  } else {
    badge.textContent = '🌐 ' + (v.switch_name || 'Connecté');
    badge.className = 'badge running';
    netBtn.textContent = '🔒 Couper Réseau (Sandbox)';
  }
  nestedBtn.textContent = v.nested_virt ? '🐳 Nested Virt : ACTIVÉ' : '🐳 Activer Nested Virt (Docker)';
}

document.getElementById('btn-sb-toggle-net').addEventListener('click', async () => {
  const cur = vms.find(x => x.ism === selectedName);
  if (!cur) return;
  const isolated = cur.reseau === 'aucun' || cur.sandbox_mode;
  try {
    await api('/api/vms/sandbox', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ ism: cur.ism, action: isolated ? 'connect' : 'isolate' })
    });
    showToast(isolated ? '[🌐] Réseau rétabli sur Default Switch.' : '[🛡] VM isolée (Blech Réseau · Sandbox) !');
    await refreshVMs();
  } catch (err) { showToast(err.message, true); }
});

document.getElementById('btn-sb-save').addEventListener('click', async () => {
  if (!selectedName) return;
  showToast('Sauvegarde du point propre Sandbox_Clean...');
  try {
    await api('/api/vms/sandbox', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ ism: selectedName, action: 'snapshot' })
    });
    showToast('[🛡] Point propre Sandbox_Clean sauvegardé !');
    loadSnapshots(selectedName);
  } catch (err) { showToast(err.message, true); }
});

document.getElementById('btn-sb-reset').addEventListener('click', async () => {
  if (!selectedName) return;
  if (!confirm(`Réinitialiser '${selectedName}' vers son état propre 'Sandbox_Clean' ? Toutes les modifications récentes seront annulées.`)) return;
  try {
    await api('/api/vms/sandbox', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ ism: selectedName, action: 'reset' })
    });
    showToast('[🧹] Sandbox réinitialisée au point propre !');
    await refreshVMs();
  } catch (err) { showToast(err.message, true); }
});

document.getElementById('btn-hv-nested').addEventListener('click', async () => {
  const cur = vms.find(x => x.ism === selectedName);
  if (!cur) return;
  try {
    await api('/api/vms/nested', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ ism: cur.ism, enabled: !cur.nested_virt })
    });
    showToast(!cur.nested_virt ? '[🐳] Virtualisation imbriquée activée !' : '[🐳] Virtualisation imbriquée désactivée.');
    await refreshVMs();
  } catch (err) { showToast(err.message, true); }
});

document.getElementById('btn-hv-enhanced').addEventListener('click', async () => {
  if (!selectedName) return;
  try {
    await api('/api/vms/enhanced?ism=' + encodeURIComponent(selectedName), { method: 'POST' });
    showToast('[🔊] Session Avancée Audio/RDP (HvSocket) activée !');
  } catch (err) { showToast(err.message, true); }
});

document.getElementById('btn-hv-compact').addEventListener('click', async () => {
  if (!selectedName) return;
  showToast('Compactage du disque VHDX en cours...');
  try {
    const res = await api('/api/vms/compact?ism=' + encodeURIComponent(selectedName), { method: 'POST' });
    showToast('[🗜] ' + (res.message || 'Disque compacté !'));
    await refreshVMs();
  } catch (err) { showToast(err.message, true); }
});

// TunShare (Pont Fichiers & Presse-Papiers Hôte <-> VM)
let lastShareState = null;

async function refreshTunShare() {
  try {
    const st = await api('/api/share/status');
    lastShareState = st;
    const badge = document.getElementById('share-status-badge');
    const toggleBtn = document.getElementById('btn-share-toggle');
    const box = document.getElementById('share-connect-box');
    document.getElementById('share-folder-path').textContent = st.folder || '';

    if (st.enabled) {
      badge.textContent = 'Actif · Sécurisé PIN';
      badge.className = 'badge running';
      toggleBtn.textContent = '⏹ Désactiver TunShare';
      box.classList.remove('hidden');
      const primaryURL = (st.urls && st.urls[0]) ? st.urls[0] : `http://${st.primary_ip}:${st.port}`;
      document.getElementById('share-url-display').textContent = primaryURL;
      document.getElementById('share-pin-display').textContent = st.pin || '------';
    } else {
      badge.textContent = 'Désactivé';
      badge.className = 'badge stopped';
      toggleBtn.textContent = '▶ Activer TunShare';
      box.classList.add('hidden');
    }

    const files = await api('/api/share/files');
    const listEl = document.getElementById('share-file-list');
    if (!files || !files.length) {
      listEl.innerHTML = '<div class="muted">Aucun fichier dans TunShare. Glisse un fichier ci-dessus ou ouvre le dossier sur Windows.</div>';
    } else {
      listEl.innerHTML = files.map(f => `
        <div class="snap-item">
          <div>
            <strong>${esc(f.name)}</strong>
            <div class="muted" style="margin:2px 0 0;font-size:11.5px">${esc(f.size_str)} · ${esc(f.mod_time)}</div>
          </div>
          <div class="btn-group">
            <a class="btn btn-glass btn-sm" href="/api/share/download?name=${encodeURIComponent(f.name)}" download="${esc(f.name)}">⬇ Télécharger</a>
            <button class="btn btn-danger-outline btn-sm" data-del-share="${esc(f.name)}">🗑</button>
          </div>
        </div>
      `).join('');
      listEl.querySelectorAll('[data-del-share]').forEach(btn => {
        btn.addEventListener('click', async () => {
          const fname = btn.getAttribute('data-del-share');
          await api('/api/share/delete?name=' + encodeURIComponent(fname), { method: 'POST' });
          showToast(`[🗑] '${fname}' supprimé de TunShare.`);
          refreshTunShare();
        });
      });
    }
  } catch (err) {
    showToast(err.message, true);
  }
}

document.getElementById('btn-share-toggle').addEventListener('click', async () => {
  const want = !(lastShareState && lastShareState.enabled);
  try {
    await api('/api/share/toggle', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ enabled: want })
    });
    showToast(want ? '[📁] Pont TunShare activé !' : '[📁] Pont TunShare désactivé.');
    refreshTunShare();
  } catch (err) { showToast(err.message, true); }
});

document.getElementById('btn-share-open-dir').addEventListener('click', async () => {
  await api('/api/share/open-folder', { method: 'POST' }).catch(() => {});
});
document.getElementById('btn-share-refresh').addEventListener('click', refreshTunShare);

document.getElementById('btn-share-type-url').addEventListener('click', () => {
  if (!lastShareState || !lastShareState.urls || !lastShareState.urls.length) return;
  const u = lastShareState.urls[0];
  activateTab('screen');
  setTimeout(() => {
    sendScreenInput({ type: 'text', text: u });
    showToast(`[⌨] Adresse '${u}' envoyée dans la VM !`);
  }, 250);
});

async function uploadShareFiles(fileList) {
  for (const file of fileList) {
    const fd = new FormData();
    fd.append('file', file);
    const res = await fetch('/api/share/upload', { method: 'POST', body: fd });
    if (!res.ok) showToast(`Erreur upload ${file.name}`, true);
  }
  showToast('[📤] Fichier(s) ajouté(s) dans TunShare !');
  refreshTunShare();
}

const dropzone = document.getElementById('share-dropzone');
const fileInput = document.getElementById('share-file-input');
dropzone.addEventListener('click', () => fileInput.click());
fileInput.addEventListener('change', () => {
  if (fileInput.files.length) uploadShareFiles(fileInput.files);
  fileInput.value = '';
});
dropzone.addEventListener('dragover', (e) => { e.preventDefault(); dropzone.classList.add('dragover'); });
dropzone.addEventListener('dragleave', () => dropzone.classList.remove('dragover'));
dropzone.addEventListener('drop', (e) => {
  e.preventDefault();
  dropzone.classList.remove('dragover');
  if (e.dataTransfer.files && e.dataTransfer.files.length) uploadShareFiles(e.dataTransfer.files);
});

// Switch de Langue (Derja / FR / EN)
const I18N = {
  tn: {
    new_vm: 'Asna3 VM Jdida', vms_ready: 'VMs 7adhra & Te5dem', diagnostic: '⚙ Thabbet (Diag)',
    hero_create: '⚡ Asna3 VM Native (Zorin / Windows / Linux)', hero_lab: '🧬 Lab TunCore Silicium',
    kpi_total: 'Jumlah VMs', kpi_running: 'Te5dem Tawa', kpi_hv: 'VMs Natives Hyper-V', kpi_qm: 'VMs Option QEMU',
    tab_screen: '🖥 Écran Intégré', tab_overview: '📊 Cockpit (Nadhra 3amma)', tab_share: '📁 Partage & Fichiers',
    tab_settings: '⚙ Configuration', tab_snapshots: '📸 Snapshots', tab_logs: '📜 Logs',
    activity_log: 'Journal d\'activité', refresh: '↻ Rafrichir', cancel: 'Battel', create_vm_btn: '⚡ Asna3 el VM',
    start: '▶ 5addem', stop: '⏹ Wa99ef', resume: '⏯ Kammel', reboot: '↻ 3awed'
  },
  fr: {
    new_vm: 'Nouvelle VM', vms_ready: 'VMs Actives & Prêtes', diagnostic: '⚙ Diagnostic',
    hero_create: '⚡ Créer une VM Native (Zorin / Windows / Linux)', hero_lab: '🧬 Labo TunCore Silicium',
    kpi_total: 'Machines Totales', kpi_running: 'En Exécution', kpi_hv: 'VMs Natives Hyper-V', kpi_qm: 'VMs Option QEMU',
    tab_screen: '🖥 Écran Intégré', tab_overview: '📊 Cockpit & Sécurité', tab_share: '📁 Partage & Fichiers',
    tab_settings: '⚙ Configuration', tab_snapshots: '📸 Snapshots', tab_logs: '📜 Journal',
    activity_log: 'Journal d\'activité', refresh: '↻ Actualiser', cancel: 'Annuler', create_vm_btn: '⚡ Créer la VM',
    start: '▶ Démarrer', stop: '⏹ Arrêter', resume: '⏯ Reprendre', reboot: '↻ Redémarrer'
  },
  en: {
    new_vm: 'New VM', vms_ready: 'Active & Ready VMs', diagnostic: '⚙ Diagnostics',
    hero_create: '⚡ Create Native VM (Zorin / Windows / Linux)', hero_lab: '🧬 TunCore Silicon Lab',
    kpi_total: 'Total Machines', kpi_running: 'Running', kpi_hv: 'Native Hyper-V VMs', kpi_qm: 'QEMU Option VMs',
    tab_screen: '🖥 Integrated Screen', tab_overview: '📊 Cockpit & Security', tab_share: '📁 File & Clipboard Share',
    tab_settings: '⚙ Settings', tab_snapshots: '📸 Snapshots', tab_logs: '📜 Logs',
    activity_log: 'Activity Log', refresh: '↻ Refresh', cancel: 'Cancel', create_vm_btn: '⚡ Create VM',
    start: '▶ Start', stop: '⏹ Stop', resume: '⏯ Resume', reboot: '↻ Reboot'
  }
};

function applyLanguage(lang) {
  const dict = I18N[lang] || I18N.tn;
  document.querySelectorAll('.lang-btn').forEach(b => b.classList.toggle('active', b.getAttribute('data-lang') === lang));
  document.querySelectorAll('[data-i18n]').forEach(el => {
    const key = el.getAttribute('data-i18n');
    if (key && dict[key] !== undefined) el.textContent = dict[key];
  });
  const bStart = document.querySelector('[data-action="khaddem"]');
  const bStop = document.querySelector('[data-action="wa9ef"]');
  const bRes = document.querySelector('[data-action="kammel"]');
  const bReb = document.querySelector('[data-action="3awed"]');
  if (bStart) bStart.textContent = dict.start;
  if (bStop) bStop.textContent = dict.stop;
  if (bRes) bRes.textContent = dict.resume;
  if (bReb) bReb.textContent = dict.reboot;
  try { localStorage.setItem('tunbox_lang', lang); } catch (_) {}
}

document.querySelectorAll('.lang-btn').forEach(btn => {
  btn.addEventListener('click', () => applyLanguage(btn.getAttribute('data-lang')));
});
try {
  const savedLang = localStorage.getItem('tunbox_lang');
  if (savedLang && I18N[savedLang]) applyLanguage(savedLang);
} catch (_) {}

// =====================================================================
// TunBox Studio 5.0 Kerkennah — Telemetry, Blueprints, Export & Ctrl+K
// =====================================================================
async function refreshHostTelemetry() {
  try {
    const t = await api('/api/host/telemetry');
    const cpuEl = document.getElementById('tel-cpu');
    const ramEl = document.getElementById('tel-ram');
    if (cpuEl) cpuEl.textContent = `${t.cpu_cores || '?'} cœurs (${t.arch || 'amd64'})`;
    if (ramEl && t.memory && t.memory.total_mb) {
      const availGB = (t.memory.avail_mb / 1024).toFixed(1);
      const totGB = (t.memory.total_mb / 1024).toFixed(1);
      ramEl.textContent = `${availGB} Go / ${totGB} Go (${t.memory.used_percent}% utilisé)`;
    }
  } catch (_) {}
}
refreshHostTelemetry();
setInterval(refreshHostTelemetry, 8000);

// Kerkennah 1-Click Blueprints
const KERKENNAH_BLUEPRINTS = {
  'desktop-linux': { name: 'Kerkennah_Linux_Workstation', os: 'linux', cpu: 4, ram: 4096, disk: 40, net: 'nat', notes: 'Blueprint Kerkennah 5.0 — Linux Workstation' },
  'cyber-sandbox': { name: 'Kerkennah_Cyber_Sandbox', os: 'linux', cpu: 2, ram: 4096, disk: 30, net: 'aucun', notes: 'Blueprint Kerkennah 5.0 — Air-Gap Security Sandbox' },
  'devops-cloud':  { name: 'Kerkennah_DevOps_Lab', os: 'linux', cpu: 4, ram: 8192, disk: 60, net: 'nat', notes: 'Blueprint Kerkennah 5.0 — Docker & Kubernetes Nested Lab' },
  'telecom-5g':    { name: 'Kerkennah_5G_NetLab', os: 'linux', cpu: 4, ram: 8192, disk: 50, net: 'pont', notes: 'Blueprint Kerkennah 5.0 — Telecom / 5G Core & SDN Lab' }
};

function applyKerkennahBlueprint(bpId) {
  const bp = KERKENNAH_BLUEPRINTS[bpId];
  if (!bp) return;
  const openBtn = document.getElementById('btn-open-create');
  if (openBtn) openBtn.click();
  setTimeout(() => {
    const setVal = (id, val) => { const el = document.getElementById(id); if (el) el.value = String(val); };
    setVal('c-ism', bp.name);
    setVal('c-os', bp.os);
    setVal('c-mokh', bp.cpu);
    setVal('c-dhakra', bp.ram);
    setVal('c-disque', bp.disk);
    setVal('c-reseau', bp.net);
    setVal('c-notes', bp.notes);
    const netEl = document.getElementById('c-reseau');
    if (netEl) netEl.dispatchEvent(new Event('change'));
    showToast(`🏝 Blueprint '${bp.name}' pré-rempli — choisis ton ISO et clique sur Créer !`);
  }, 40);
}

document.querySelectorAll('.blueprint-card').forEach(card => {
  card.addEventListener('click', () => applyKerkennahBlueprint(card.getAttribute('data-bp')));
});

// Export Portable VM Blueprint (.tunbox.json)
document.getElementById('btn-export-bp').addEventListener('click', () => {
  if (!selectedName) return;
  window.location.href = '/api/vms/export?ism=' + encodeURIComponent(selectedName);
  showToast(`📦 Blueprint portable exporté pour '${selectedName}'.`);
});

// Command Palette (Ctrl+K)
const cmdkModal = document.getElementById('cmdk-modal');
const cmdkInput = document.getElementById('cmdk-input');
const cmdkList = document.getElementById('cmdk-list');

function buildCmdkActions() {
  const items = [
    { label: '＋ Créer une nouvelle VM', sub: 'Assistant Hyper-V / QEMU', run: () => document.getElementById('btn-open-create').click() },
    { label: '◈ Aller au Command Center', sub: 'Tableau de bord Kerkennah 5.0', run: () => goDashboard() },
    { label: '🧬 Ouvrir TunCore Silicium Lab (WHPX)', sub: 'Noyau Linux & Benchmark 0% QEMU', run: () => document.getElementById('btn-open-native').click() },
    { label: '⚙ Diagnostic Tri-Moteur', sub: 'Vérifier Hyper-V, WHPX & QEMU', run: () => loadDiagnostic(true) },
    { label: '🏝 Blueprint: Zorin / Ubuntu Workstation', sub: '4 vCPU · 4 Go · NAT', run: () => applyKerkennahBlueprint('desktop-linux') },
    { label: '🛡 Blueprint: CyberSec Air-Gap Sandbox', sub: '2 vCPU · 4 Go · Isolé', run: () => applyKerkennahBlueprint('cyber-sandbox') },
    { label: '📡 Blueprint: Telecom / 5G & Network Lab', sub: '4 vCPU · 8 Go · Pont', run: () => applyKerkennahBlueprint('telecom-5g') }
  ];
  vms.forEach(v => {
    items.push({
      label: `🖥 Ouvrir VM : ${v.ism}`,
      sub: `${(v.engine || 'hyperv').toUpperCase()} · ${v.etat} · ${v.mokh} vCPU · ${v.dhakra_mb} Mo`,
      run: () => selectVM(v.ism)
    });
    if (v.etat_code !== 'running') {
      items.push({
        label: `▶ Démarrer ${v.ism}`,
        sub: 'Lancer la VM et ouvrir l\'écran intégré',
        run: () => { selectVM(v.ism); setTimeout(() => runVMAction('khaddem', null), 120); }
      });
    } else {
      items.push({
        label: `⏹ Arrêter ${v.ism}`,
        sub: 'Arrêt propre de la VM',
        run: () => { selectVM(v.ism); setTimeout(() => runVMAction('wa9ef', null), 120); }
      });
    }
  });
  return items;
}

function renderCmdk(query = '') {
  const q = query.trim().toLowerCase();
  const list = buildCmdkActions().filter(it => !q || it.label.toLowerCase().includes(q) || it.sub.toLowerCase().includes(q));
  cmdkList.innerHTML = '';
  if (!list.length) {
    cmdkList.innerHTML = '<div class="muted" style="padding:12px">Aucune action trouvée.</div>';
    return;
  }
  list.slice(0, 12).forEach((it, idx) => {
    const btn = document.createElement('button');
    btn.className = 'cmdk-item' + (idx === 0 ? ' active' : '');
    btn.innerHTML = `<span>${esc(it.label)}</span><span class="cmdk-item-sub">${esc(it.sub)}</span>`;
    btn.addEventListener('click', () => { closeCmdk(); it.run(); });
    cmdkList.appendChild(btn);
  });
}

function openCmdk() {
  cmdkModal.classList.remove('hidden');
  cmdkInput.value = '';
  renderCmdk('');
  setTimeout(() => cmdkInput.focus(), 20);
}
function closeCmdk() {
  cmdkModal.classList.add('hidden');
}

document.getElementById('btn-open-cmdk').addEventListener('click', openCmdk);
cmdkModal.addEventListener('click', (e) => { if (e.target === cmdkModal) closeCmdk(); });
cmdkInput.addEventListener('input', () => renderCmdk(cmdkInput.value));
cmdkInput.addEventListener('keydown', (e) => {
  if (e.key === 'Escape') { closeCmdk(); return; }
  if (e.key === 'Enter') {
    const first = cmdkList.querySelector('.cmdk-item');
    if (first) first.click();
  }
});

document.addEventListener('keydown', (e) => {
  if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') {
    e.preventDefault();
    if (cmdkModal.classList.contains('hidden')) openCmdk();
    else closeCmdk();
  } else if (e.key === 'Escape' && !cmdkModal.classList.contains('hidden')) {
    closeCmdk();
  }
});

// =====================================================================
// TunBox Studio 5.0 Kerkennah — Silicon Core (VirtIO-Blk + Framebuffer + i8042)
// =====================================================================
async function refreshNativeDisk() {
  try {
    const d = await api('/api/native/disk');
    const b = document.getElementById('nl-disk-badge');
    const m = document.getElementById('nl-disk-msg');
    if (d.exists) {
      b.textContent = `Prêt · ${d.size_mb} Mo`;
      b.className = 'badge running';
      m.textContent = `${d.path} (${d.sectors} secteurs · MMIO ${d.mmio_base})`;
    } else {
      b.textContent = 'Non créé';
      b.className = 'badge stopped';
    }
  } catch (_) {}
}
refreshNativeDisk();

document.getElementById('btn-nl-disk-create').addEventListener('click', async function () {
  this.disabled = true;
  const sz = parseInt(document.getElementById('nl-disk-size').value, 10) || 1024;
  try {
    const d = await api('/api/native/disk', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ size_mb: sz })
    });
    showToast(`💾 Disque VirtIO-Blk prêt (${d.size_mb} Mo) !`);
    refreshNativeDisk();
  } catch (e) {
    showToast(e.message, true);
  } finally {
    this.disabled = false;
  }
});

let nlFbActive = false;
document.getElementById('btn-nl-fb-toggle').addEventListener('click', function () {
  const img = document.getElementById('nl-fb-img');
  const ph = document.getElementById('nl-fb-placeholder');
  nlFbActive = !nlFbActive;
  if (nlFbActive) {
    img.src = '/api/native/linux/screen?fps=12&t=' + Date.now();
    img.classList.remove('hidden');
    ph.classList.add('hidden');
    this.textContent = '⏹ Couper Flux Framebuffer';
  } else {
    img.removeAttribute('src');
    img.classList.add('hidden');
    ph.classList.remove('hidden');
    this.textContent = '▶ Activer Flux Framebuffer';
  }
});

const nlFbStage = document.getElementById('nl-fb-stage');
function sendNativeKey(e, release) {
  if (!nlFbActive) return;
  const sc = codeToPS2Bytes(e.code, release);
  if (!sc) return;
  e.preventDefault();
  api('/api/native/linux/key', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ scancodes: sc })
  }).catch(() => {});
}
nlFbStage.addEventListener('keydown', e => sendNativeKey(e, false));
nlFbStage.addEventListener('keyup', e => sendNativeKey(e, true));

function sendNativeMouse(buttons, dx, dy) {
  if (!nlFbActive || (!buttons && !dx && !dy)) return;
  api('/api/native/linux/mouse', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ buttons, dx, dy })
  }).catch(() => {});
}
nlFbStage.addEventListener('pointerdown', e => {
  if (!nlFbActive) return;
  nlFbStage.focus();
  nlFbStage.setPointerCapture?.(e.pointerId);
  sendNativeMouse(e.buttons & 0x07, 0, 0);
});
nlFbStage.addEventListener('pointerup', e => {
  if (!nlFbActive) return;
  sendNativeMouse(0, 0, 0);
});
nlFbStage.addEventListener('pointermove', e => {
  if (!nlFbActive || (!e.movementX && !e.movementY)) return;
  sendNativeMouse(e.buttons & 0x07, e.movementX, e.movementY);
});
