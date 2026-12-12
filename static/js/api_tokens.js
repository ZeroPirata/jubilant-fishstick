// ── Perfil → Acesso por API: tokens pessoais só de leitura ──

async function loadApiTokens() {
  const tbody = document.getElementById('apitokens-body');
  try {
    const res = await api.get('/users/me/api-tokens');
    if (!res.ok) throw new Error('status ' + res.status);
    const list = (await res.json()).data || [];
    tbody.innerHTML = list.length ? list.map(t => {
      const state = t.active ? '<span class="badge badge-completed">Ativo</span>'
        : t.revoked_at ? '<span class="badge badge-error">Revogado</span>'
        : '<span class="badge badge-pending">Vencido</span>';
      const action = t.active
        ? `<button class="btn-delete" title="Revogar" onclick="revokeApiToken('${escStr(t.id)}', this)">✕</button>`
        : '';
      return `
      <tr>
        <td data-label="Nome" title="Criado em ${fmtDay(t.created_at)}">${escStr(t.name)}</td>
        <td data-label="Token"><code>${escStr(t.prefix)}…</code></td>
        <td data-label="Último uso">${t.last_used_at ? fmtDate(t.last_used_at) : 'nunca'}</td>
        <td data-label="Vence">${t.expires_at ? fmtDay(t.expires_at) : 'não vence'}</td>
        <td data-label="Situação">${state}</td>
        <td class="actions-cell">${action}</td>
      </tr>`;
    }).join('') : '<tr><td colspan="6" class="empty">Nenhum token. Crie um para uma ferramenta ler as suas vagas.</td></tr>';
  } catch (e) {
    tbody.innerHTML = `<tr><td colspan="6" class="empty">Erro ao carregar: ${escStr(e.message)}</td></tr>`;
  }
}

async function createApiToken() {
  const name = document.getElementById('at-name').value.trim();
  if (!name) { toast('Dê um nome ao token.', 'error'); return; }
  const days = document.getElementById('at-days').value;
  const body = { name, expires_in_days: days === 'never' ? null : Number(days) };
  const btn = document.getElementById('at-create-btn');
  btn.disabled = true;
  try {
    const res = await api.post('/users/me/api-tokens', body);
    const json = await res.json().catch(() => ({}));
    if (!res.ok) { toast(json.error || 'Erro ao criar token.', 'error'); return; }
    document.getElementById('at-new-value').value = json.data.token;
    document.getElementById('at-new').classList.remove('hidden');
    document.getElementById('at-name').value = '';
    loadApiTokens();
  } catch (e) { toast(e.message, 'error'); }
  finally { btn.disabled = false; }
}

async function copyApiToken() {
  const input = document.getElementById('at-new-value');
  try {
    await navigator.clipboard.writeText(input.value);
    toast('Token copiado.');
  } catch (_) {
    input.select();
    toast('Selecione e copie com Ctrl+C.', 'error');
  }
}

// O token some da tela: depois disso só dá para revogar e criar outro.
function hideNewApiToken() {
  document.getElementById('at-new-value').value = '';
  document.getElementById('at-new').classList.add('hidden');
}

async function revokeApiToken(id, btn) {
  if (!await confirmDialog('Revogar este token? Quem usa ele perde o acesso na hora.')) return;
  btn.disabled = true;
  try {
    const res = await api.delete(`/users/me/api-tokens/${id}`);
    if (!res.ok && res.status !== 404) { toast('Erro ao revogar.', 'error'); btn.disabled = false; return; }
    toast('Token revogado.');
    loadApiTokens();
  } catch (e) { toast(e.message, 'error'); btn.disabled = false; }
}
