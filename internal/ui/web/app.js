let vms = [];
let selectedName = null;
let toastTimer = null;

function esc(str) {
  return String(str ?? '')
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;');
}

function showToast(msg, isError = false) {
  const el = document.getElementById('toast');
  el.textContent = msg;
  el.classList.toggle('error', isError);
  el.classList.remove('hidden');
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => el.classList.add('hidden'), 4200);
}

async function api(url, options = {}) {
  const res = await fetch(url, options);
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    throw new Error(data.error || 'Ghalta ma n3arfouhech');
  }
  return data;
}

async function loadDiagnostic(openModal = false) {
  try {
    const d = await api('/api/diag');
    const banner = document.getElementById('diag-banner');
    if (!d.pret) {
      banner.textContent = '[TANBIH] ' + d.message;
      banner.classList.remove('hidden');
    } else {
      banner.classList.add('hidden');
    }
    if (openModal) {
      const box = document.getElementById('diag-content');
      box.innerHTML = [
        ['Système hôte', `${d.os} (${d.arch}) — ${d.cpu_hote} cœurs CPU`],
        ['Accélération', d.accel_defaut],
        ['QEMU', d.qemu_path ? `${d.qemu_path} (${d.qemu_version})` : 'Mouch mawjoud'],
        ['QEMU-IMG', d.qemu_img_path ? `${d.qemu_img_path} (${d.qemu_img_version})` : 'Mouch mawjoud'],
        ['Dossier VMs', d.dossier_vms],
        ['État global', d.message]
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
    if (selectedName) {
      const found = vms.find(v => v.ism === selectedName);
      if (found) {
        renderDetail(found);
      } else {
        selectedName = null;
        showWelcome();
      }
    } else if (vms.length > 0) {
      selectVM(vms[0].ism);
    } else {
      showWelcome();
    }
  } catch (err) {
    showToast(err.message, true);
  }
}

function showWelcome() {
  document.getElementById('welcome-view').classList.remove('hidden');
  document.getElementById('vm-detail').classList.add('hidden');
}

function renderSidebar() {
  const list = document.getElementById('vm-list');
  if (vms.length === 0) {
    list.innerHTML = '<div class="empty-side">Ma famma 7atta VM taw.</div>';
    return;
  }
  list.innerHTML = '';
  vms.forEach(v => {
    const item = document.createElement('div');
    item.className = 'vm-item' + (v.ism === selectedName ? ' active' : '');
    item.innerHTML = `
      <div>
        <div class="vm-item-name">${esc(v.ism)}</div>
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
  const vm = vms.find(v => v.ism === ism);
  if (!vm) return;
  document.getElementById('welcome-view').classList.add('hidden');
  document.getElementById('vm-detail').classList.remove('hidden');
  renderSidebar();
  renderDetail(vm);
  fillSettingsForm(vm);
  loadSnapshots(ism);
  loadLogs(ism);
}

function renderDetail(v) {
  document.getElementById('d-ism').textContent = v.ism;
  const badge = document.getElementById('d-badge');
  badge.textContent = v.etat;
  badge.className = 'badge ' + v.etat_code;
  document.getElementById('d-meta').textContent =
    `OS: ${v.type_os.toUpperCase()} · Affichage: ${v.affichage} · QMP: 127.0.0.1:${v.port_qmp}`;

  document.getElementById('o-mokh').textContent = `${v.mokh} vCPU`;
  document.getElementById('o-dhakra').textContent = `${v.dhakra_mb} Mo`;
  document.getElementById('o-disque').textContent = `${v.disque_gb} Go (${v.disque_reel})`;
  document.getElementById('o-reseau').textContent = v.reseau === 'nat' ? 'NAT' : 'Isolée';

  const rows = [
    ['Fichier disque', v.disque_path],
    ['Image ISO', v.iso || 'Mafammech ISO mrakkba'],
    ['Ports redirigés', v.ports || 'Aucun'],
    ['Dossier partagé', v.dossier_partage || 'Aucun'],
    ['Adresse VNC (si VNC)', v.vnc_adresse],
    ['Accélération', v.accel],
    ['Audio', v.audio ? 'Activé (Intel HDA)' : 'Désactivé'],
    ['Notes', v.notes || '—']
  ];
  document.getElementById('o-details').innerHTML = rows
    .map(([k, val]) => `<div class="kv-key">${esc(k)}</div><div class="kv-val">${esc(val)}</div>`)
    .join('');
}

function fillSettingsForm(v) {
  document.getElementById('s-os').value = v.type_os || 'linux';
  document.getElementById('s-affichage').value = v.affichage || 'fenetre';
  document.getElementById('s-mokh').value = v.mokh;
  document.getElementById('s-dhakra').value = v.dhakra_mb;
  document.getElementById('s-reseau').value = v.reseau || 'nat';
  document.getElementById('s-accel').value = v.accel || 'auto';
  document.getElementById('s-iso').value = v.iso || '';
  document.getElementById('s-ports').value = v.ports || '';
  document.getElementById('s-partage').value = v.dossier_partage || '';
  document.getElementById('s-notes').value = v.notes || '';
  document.getElementById('s-audio').checked = !!v.audio;
}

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
      tr.innerHTML = `
        <td>${esc(s.id)}</td>
        <td><strong>${esc(s.tag)}</strong></td>
        <td>${esc(s.taille)}</td>
        <td>${esc(s.date)}</td>
        <td>
          <button class="btn btn-sec btn-snap-restore">Rja3</button>
          <button class="btn btn-danger btn-snap-del">Fassakh</button>
        </td>
      `;
      tr.querySelector('.btn-snap-restore').addEventListener('click', () => snapAction('restore', s.tag));
      tr.querySelector('.btn-snap-del').addEventListener('click', () => snapAction('delete', s.tag));
      tbody.appendChild(tr);
    });
  } catch (err) {
    tbody.innerHTML = `<tr><td colspan="5" class="muted">${esc(err.message)}</td></tr>`;
  }
}

async function snapAction(action, tag) {
  if (!selectedName) return;
  try {
    await api('/api/snapshots', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ ism: selectedName, action, tag })
    });
    showToast(`[MREIGUEL] Snapshot '${tag}' (${action}) t3adda b naja7.`);
    loadSnapshots(selectedName);
  } catch (err) {
    showToast(err.message, true);
  }
}

async function loadLogs(ism) {
  try {
    const res = await api('/api/logs?ism=' + encodeURIComponent(ism));
    document.getElementById('logs-box').textContent = res.logs || '';
  } catch (err) {
    document.getElementById('logs-box').textContent = err.message;
  }
}

document.querySelectorAll('.toolbar button[data-action]').forEach(btn => {
  btn.addEventListener('click', async () => {
    if (!selectedName) return;
    const cmd = btn.getAttribute('data-action');
    try {
      await api(`/api/vms/action?cmd=${encodeURIComponent(cmd)}&ism=${encodeURIComponent(selectedName)}`, { method: 'POST' });
      showToast(`[MREIGUEL] Amr '${cmd}' 3la '${selectedName}' tba3ath.`);
      setTimeout(() => { refreshVMs(); loadLogs(selectedName); }, 650);
    } catch (err) {
      showToast(err.message, true);
    }
  });
});

document.querySelectorAll('.tab').forEach(tab => {
  tab.addEventListener('click', () => {
    const name = tab.getAttribute('data-tab');
    document.querySelectorAll('.tab').forEach(t => t.classList.toggle('active', t === tab));
    document.querySelectorAll('.tab-panel').forEach(p => p.classList.toggle('active', p.id === 'tab-' + name));
    if (name === 'logs' && selectedName) loadLogs(selectedName);
    if (name === 'snapshots' && selectedName) loadSnapshots(selectedName);
  });
});

function openCreateModal() {
  document.getElementById('modal-create').classList.remove('hidden');
  document.getElementById('c-ism').focus();
}
function closeCreateModal() {
  document.getElementById('modal-create').classList.add('hidden');
}

document.getElementById('btn-open-create').addEventListener('click', openCreateModal);
document.getElementById('btn-welcome-create').addEventListener('click', openCreateModal);
document.getElementById('btn-close-modal').addEventListener('click', closeCreateModal);
document.getElementById('btn-cancel-modal').addEventListener('click', closeCreateModal);

document.getElementById('c-os').addEventListener('change', (e) => {
  if (e.target.value === 'windows') {
    document.getElementById('c-dhakra').value = 4096;
    document.getElementById('c-disque').value = 50;
  } else {
    document.getElementById('c-dhakra').value = 2048;
    document.getElementById('c-disque').value = 25;
  }
});

document.getElementById('form-create').addEventListener('submit', async (e) => {
  e.preventDefault();
  const payload = {
    ism: document.getElementById('c-ism').value.trim(),
    type_os: document.getElementById('c-os').value,
    affichage: document.getElementById('c-affichage').value,
    mokh: parseInt(document.getElementById('c-mokh').value, 10),
    dhakra_mb: parseInt(document.getElementById('c-dhakra').value, 10),
    disque_gb: parseInt(document.getElementById('c-disque').value, 10),
    ports: document.getElementById('c-ports').value.trim(),
    iso: document.getElementById('c-iso').value.trim(),
    reseau: 'nat',
    accel: 'auto'
  };
  try {
    await api('/api/vms/create', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload)
    });
    closeCreateModal();
    document.getElementById('form-create').reset();
    showToast(`[MREIGUEL] VM '${payload.ism}' tasn3et b naja7 !`);
    selectedName = payload.ism;
    await refreshVMs();
  } catch (err) {
    showToast(err.message, true);
  }
});

document.getElementById('form-settings').addEventListener('submit', async (e) => {
  e.preventDefault();
  if (!selectedName) return;
  const payload = {
    ism: selectedName,
    type_os: document.getElementById('s-os').value,
    affichage: document.getElementById('s-affichage').value,
    mokh: parseInt(document.getElementById('s-mokh').value, 10),
    dhakra_mb: parseInt(document.getElementById('s-dhakra').value, 10),
    reseau: document.getElementById('s-reseau').value,
    accel: document.getElementById('s-accel').value,
    iso: document.getElementById('s-iso').value.trim(),
    ports: document.getElementById('s-ports').value.trim(),
    dossier_partage: document.getElementById('s-partage').value.trim(),
    notes: document.getElementById('s-notes').value.trim(),
    audio: document.getElementById('s-audio').checked
  };
  try {
    await api('/api/vms/update', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload)
    });
    showToast('[MREIGUEL] El paramètres tsajlou.');
    await refreshVMs();
  } catch (err) {
    showToast(err.message, true);
  }
});

document.getElementById('btn-create-snap').addEventListener('click', () => {
  const tag = document.getElementById('snap-tag').value.trim();
  if (!tag) {
    showToast('A3ti ism lel taswira 9bal !', true);
    return;
  }
  snapAction('create', tag).then(() => { document.getElementById('snap-tag').value = ''; });
});

document.getElementById('btn-resize-disk').addEventListener('click', async () => {
  if (!selectedName) return;
  const val = prompt(`9addech t7eb tzid men Go lel disque mta3 '${selectedName}' ?`, '10');
  if (!val) return;
  const extra = parseInt(val, 10);
  try {
    await api('/api/vms/resize', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ ism: selectedName, extra_gb: extra })
    });
    showToast(`[MREIGUEL] Zedna +${extra} Go lel disque.`);
    refreshVMs();
  } catch (err) {
    showToast(err.message, true);
  }
});

document.getElementById('btn-clone-vm').addEventListener('click', async () => {
  if (!selectedName) return;
  const cible = prompt(`Ism el VM el jdida (copie men '${selectedName}') :`, selectedName + '-copie');
  if (!cible) return;
  try {
    showToast('9a3din nna9lou fil disque, estanna chwaya...');
    await api('/api/vms/clone', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ source: selectedName, cible: cible.trim() })
    });
    showToast(`[MREIGUEL] VM '${cible}' tna9let b naja7.`);
    selectedName = cible.trim();
    refreshVMs();
  } catch (err) {
    showToast(err.message, true);
  }
});

document.getElementById('btn-delete-vm').addEventListener('click', async () => {
  if (!selectedName) return;
  if (!confirm(`Met2aked t7eb tfassakh el VM '${selectedName}' w el disque mte3ha bel koll ?`)) return;
  try {
    await api(`/api/vms/action?cmd=fassakh&ism=${encodeURIComponent(selectedName)}`, { method: 'POST' });
    showToast(`[MREIGUEL] VM '${selectedName}' tfasskhet.`);
    selectedName = null;
    refreshVMs();
  } catch (err) {
    showToast(err.message, true);
  }
});

document.getElementById('btn-refresh').addEventListener('click', refreshVMs);
document.getElementById('btn-reload-logs').addEventListener('click', () => selectedName && loadLogs(selectedName));
document.getElementById('btn-diag').addEventListener('click', () => loadDiagnostic(true));
document.getElementById('btn-close-diag').addEventListener('click', () => {
  document.getElementById('modal-diag').classList.add('hidden');
});

loadDiagnostic(false);
refreshVMs();
setInterval(refreshVMs, 5000);
