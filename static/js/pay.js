// ── Remuneração: "esta vaga compensa?" ──
// Perfil → Remuneração atual: quanto você recebe hoje (salário + benefícios).
// Tela da vaga → Remuneração: salário e benefícios do anúncio (ou a estimativa que você
// gravou, com a fonte) e se o total fica acima ou abaixo do seu atual.
// Lista de vagas: um selo "acima" / "abaixo" / "na faixa".

const brl = v => v == null ? '—' : 'R$ ' + Number(v).toLocaleString('pt-BR', { minimumFractionDigits: 0, maximumFractionDigits: 0 });
const _payNum = id => {
  const raw = (document.getElementById(id)?.value || '').trim();
  if (!raw) return null;
  // Aceita "8.500", "8500,50" e "8500.50".
  const s = /,\d{1,2}$/.test(raw) ? raw.replace(/\./g, '').replace(',', '.') : raw.replace(/\.(?=\d{3}(\D|$))/g, '');
  const n = Number(s.replace(/[^\d.]/g, ''));
  return Number.isFinite(n) ? n : NaN;
};
const _payVal = v => v == null ? '' : String(v).replace('.', ',');

const payVerdictInfo = {
  acima:       { label: 'Acima do seu atual', short: 'acima', cls: 'pay-up' },
  abaixo:      { label: 'Abaixo do seu atual', short: 'abaixo', cls: 'pay-down' },
  na_faixa:    { label: 'Na faixa do seu atual', short: 'na faixa', cls: 'pay-mid' },
  sem_salario: { label: 'Sem salário no anúncio', short: 'sem salário', cls: 'pay-none' },
  sem_atual:   { label: 'Preencha a sua remuneração atual', short: '', cls: 'pay-none' },
};

function payRange(min, max) {
  if (min == null && max == null) return '—';
  if (min != null && max != null && min !== max) return `${brl(min)} a ${brl(max)}`;
  if (min == null) return `até ${brl(max)}`;
  if (max == null) return `a partir de ${brl(min)}`;
  return brl(min);
}

// Selo da lista de vagas (e do cabeçalho da vaga).
function payChip(p) {
  if (!p || !p.verdict || p.verdict === 'sem_atual') return '';
  const info = payVerdictInfo[p.verdict];
  if (p.verdict === 'sem_salario') {
    return `<span class="pay-chip pay-none" title="O anúncio não traz salário. Abra a vaga → Remuneração para pesquisar a faixa e gravar uma estimativa.">💰 ?</span>`;
  }
  const est = p.estimated ? ' (est.)' : '';
  const diff = p.diff_pct != null ? ` ${p.diff_pct > 0 ? '+' : ''}${p.diff_pct}%` : '';
  const title = `Total da vaga: ${payRange(p.total_min, p.total_max)}/mês${p.estimated ? ', com valores estimados' : ''}. Seu atual: ${brl(p.current)}/mês.`;
  return `<span class="pay-chip ${info.cls}" title="${escHtml(title)}">💰 ${info.short}${diff}${est}</span>`;
}

function paySub(p) {
  if (!p) return 'salário e benefícios';
  if (p.verdict === 'sem_atual') return p.total_min != null ? `${payRange(p.total_min, p.total_max)}/mês` : (typeof _isMaster !== 'undefined' && _isMaster ? 'preencha a sua atual' : 'salário e benefícios');
  return payVerdictInfo[p.verdict]?.label.toLowerCase() || '';
}

const _payOrigin = {
  anuncio: ['do anúncio', 'fit-strong'],
  informado: ['informado', 'fit-strong'],
  estimativa: ['estimado', 'fit-partial'],
  seu_valor: ['≈ o seu atual', 'fit-partial'],
};

// Aba Remuneração da tela da vaga.
function renderPayPanel(j) {
  const p = j.pay;
  if (!p) return '<p class="jd-empty-inline">Sem dados de remuneração.</p>';
  const out = [];
  const info = payVerdictInfo[p.verdict] || payVerdictInfo.sem_atual;

  // Veredito
  // A remuneração atual é só do admin master por enquanto: os outros não veem o convite.
  if (p.verdict === 'sem_atual' && typeof _isMaster !== 'undefined' && !_isMaster) {
    // sem caixa de veredito
  } else if (p.verdict === 'sem_atual') {
    out.push(`<div class="pay-verdict pay-none"><b>Compare com o que você recebe hoje</b><p>Preencha a sua remuneração atual em <a href="#" onclick="payGoProfile(event)">Perfil → Remuneração atual</a> para ver se esta vaga fica acima ou abaixo.</p></div>`);
  } else if (p.verdict === 'sem_salario') {
    out.push(`<div class="pay-verdict pay-none"><b>O anúncio não informa o salário</b><p>Pesquise a faixa nos links abaixo e grave uma estimativa: a comparação com o seu atual (${brl(p.current)}/mês) aparece na hora.</p></div>`);
  } else {
    const diff = p.diff_pct != null ? ` <span class="pay-diff">${p.diff_pct > 0 ? '+' : ''}${p.diff_pct}% no meio da faixa</span>` : '';
    out.push(`<div class="pay-verdict ${info.cls}"><b>${info.label}</b>${diff}
      <p>Vaga: <b>${payRange(p.total_min, p.total_max)}</b>/mês somando benefícios${p.estimated ? ' <span class="pay-est">com valores estimados</span>' : ''} · Você hoje: <b>${brl(p.current)}</b>/mês.</p></div>`);
  }
  if (p.regime_warning) out.push(`<p class="pay-warn">⚠ ${escHtml(p.regime_warning)}</p>`);

  // Conta
  const srcLabel = { anuncio: 'do anúncio', estimativa: 'estimado', informado: 'informado' }[p.salary_source] || '';
  const rows = [];
  if (p.salary_source) {
    const est = p.salary_source === 'estimativa';
    rows.push(`<tr><td>Salário${p.regime ? ` (${escHtml(p.regime === 'clt_pj' ? 'CLT ou PJ' : p.regime.toUpperCase())})` : ''}</td><td class="pay-money">${payRange(p.salary_min, p.salary_max)}</td><td><span class="fit-tag ${est ? 'fit-partial' : 'fit-strong'}">${srcLabel}</span></td></tr>`);
  } else {
    rows.push(`<tr><td>Salário</td><td class="pay-money">não informado</td><td></td></tr>`);
  }
  for (const l of p.lines || []) {
    const [lbl, cls] = _payOrigin[l.origin] || [l.origin, 'fit-neutral'];
    rows.push(`<tr><td>${escHtml(l.label)}</td><td class="pay-money">${brl(l.monthly)}</td><td><span class="fit-tag ${cls}">${lbl}</span></td></tr>`);
  }
  if (p.total_min != null) rows.push(`<tr class="pay-total"><td>Total por mês</td><td class="pay-money">${payRange(p.total_min, p.total_max)}</td><td></td></tr>`);
  out.push(`<div class="jd-block"><div class="quality-group-label">A conta</div>
    <table class="pay-table"><tbody>${rows.join('')}</tbody></table>
    ${p.salary_note ? `<p class="kw-hint">${p.salary_source === 'anuncio' ? 'Trecho do anúncio' : 'Fonte'}: “${escHtml(p.salary_note)}”</p>` : ''}
    <p class="kw-hint">Benefício citado sem valor que você também tem (VR/VA, plano de saúde, PLR) entra com o seu valor de hoje, como aproximação. PLR/bônus entram divididos por 12.</p></div>`);

  // Benefícios citados
  if ((p.benefits || []).length) {
    out.push(`<div class="jd-block"><div class="quality-group-label">Benefícios citados no anúncio</div>
      <div class="jd-chips">${p.benefits.map(b => `<span class="fit-tag fit-neutral" title="${escHtml(b.snippet || '')}">${escHtml(b.label)}${b.monthly != null ? ` <small>${brl(b.monthly)}/mês</small>` : ''}</span>`).join('')}</div></div>`);
  } else {
    out.push('<div class="jd-block"><p class="jd-empty-inline">Nenhum benefício encontrado no texto da vaga.</p></div>');
  }

  // Pesquisa e estimativa
  const links = (p.research || []).map(l => `<li><a href="${escHtml(l.url)}" target="_blank" rel="noopener noreferrer">${escHtml(l.label)} ↗</a></li>`).join('');
  out.push(`<div class="jd-block"><div class="quality-group-label">Pesquisar a faixa salarial</div>
    <p class="kw-hint">Glassdoor e Indeed não permitem leitura automática: os links abrem no seu navegador. Achou a faixa? Grave abaixo com a fonte.</p>
    ${links ? `<ul class="pay-links">${links}</ul>` : ''}</div>`);
  out.push(payEstimateForm(p.estimate, p.salary_source === 'anuncio'));
  return out.join('');
}

function payEstimateForm(e, hasAdSalary) {
  e = e || { estimated: true };
  const f = (id, label, val, ph) => `<div class="field"><label for="${id}">${label}</label><input type="text" inputmode="decimal" id="${id}" value="${escHtml(_payVal(val))}" placeholder="${ph}" /></div>`;
  return `<div class="jd-block"><div class="quality-group-label">${e.salary_min != null || e.salary_max != null ? 'Sua estimativa' : 'Gravar estimativa'}</div>
    ${hasAdSalary ? '<p class="kw-hint">O anúncio já traz o salário, que vale mais que a estimativa. A estimativa ainda completa os benefícios sem valor.</p>' : ''}
    <div class="pay-form">
      ${f('pe-min', 'Salário mínimo (R$/mês)', e.salary_min, 'Ex.: 8000')}
      ${f('pe-max', 'Salário máximo (R$/mês)', e.salary_max, 'Ex.: 11000')}
      <div class="field"><label for="pe-regime">Regime</label><select id="pe-regime">
        <option value="">Não sei</option><option value="clt"${e.regime === 'clt' ? ' selected' : ''}>CLT</option><option value="pj"${e.regime === 'pj' ? ' selected' : ''}>PJ</option></select></div>
      ${f('pe-meal', 'VR/VA (R$/mês)', e.meal, 'opcional')}
      ${f('pe-health', 'Plano de saúde (R$/mês)', e.health, 'opcional')}
      ${f('pe-plr', 'PLR/bônus (R$/ano)', e.plr_annual, 'opcional')}
      ${f('pe-other', 'Outros (R$/mês)', e.other, 'opcional')}
      <div class="field"><label for="pe-source">Fonte</label><input type="text" id="pe-source" maxlength="80" value="${escHtml(e.source || '')}" placeholder="Ex.: Glassdoor, 12 salários" /></div>
      <div class="field pay-span"><label for="pe-url">Link da fonte</label><input type="url" id="pe-url" value="${escHtml(e.source_url || '')}" placeholder="https://…" /></div>
      <div class="field pay-span"><label for="pe-note">Observação</label><input type="text" id="pe-note" maxlength="300" value="${escHtml(e.note || '')}" placeholder="Ex.: média de Desenvolvedor Pleno na empresa" /></div>
      <label class="pay-check pay-span"><input type="checkbox" id="pe-estimated"${e.estimated === false ? '' : ' checked'} /> É estimativa (desmarque se o valor veio da empresa: anúncio, recrutador)</label>
    </div>
    <div class="form-actions">
      <button class="btn btn-primary btn-sm" onclick="paySaveEstimate(this)">Salvar estimativa</button>
      ${e.salary_min != null || e.salary_max != null ? '<button class="btn btn-ghost btn-sm" onclick="payDeleteEstimate(this)">Apagar</button>' : ''}
      ${e.updated_at ? `<span class="kw-hint">gravada em ${escHtml(fmtDate(e.updated_at))}</span>` : ''}
    </div></div>`;
}

async function paySaveEstimate(btn) {
  const body = {
    salary_min: _payNum('pe-min'), salary_max: _payNum('pe-max'),
    regime: document.getElementById('pe-regime').value,
    meal: _payNum('pe-meal'), health: _payNum('pe-health'), plr_annual: _payNum('pe-plr'), other: _payNum('pe-other'),
    source: document.getElementById('pe-source').value, source_url: document.getElementById('pe-url').value,
    note: document.getElementById('pe-note').value, estimated: document.getElementById('pe-estimated').checked,
  };
  if (Object.values(body).some(v => Number.isNaN(v))) { toast('Use só números nos valores (ex.: 8500 ou 8.500,00).', 'error'); return; }
  btn.disabled = true;
  try {
    const res = await api.put(`/jobs/${_jd.id}/pay-estimate`, body);
    const json = await res.json().catch(() => ({}));
    if (!res.ok) throw new Error(json.error || json.message || 'Erro ao salvar.');
    toast('Estimativa salva.');
    _jd.tab = 'pay';
    loadJobDetail();
  } catch (e) {
    toast(e.message, 'error');
    btn.disabled = false;
  }
}

async function payDeleteEstimate(btn) {
  btn.disabled = true;
  try {
    const res = await api.delete(`/jobs/${_jd.id}/pay-estimate`);
    if (!res.ok) throw new Error('Erro ao apagar.');
    toast('Estimativa apagada.');
    loadJobDetail();
  } catch (e) {
    toast(e.message, 'error');
    btn.disabled = false;
  }
}

function payGoProfile(ev) {
  ev?.preventDefault();
  _activePerfil = 'pay';
  navigateTo('perfil');
}

// ── Perfil → Remuneração atual ──
async function loadPayCurrent() {
  const box = document.getElementById('pay-current-total');
  try {
    const res = await api.get('/users/me/compensation');
    if (!res.ok) throw new Error('status ' + res.status);
    const d = await apiData(res);
    const c = d.current || {};
    const set = (id, v) => { const el = document.getElementById(id); if (el) el.value = _payVal(v || null); };
    set('pc-salary', c.salary); set('pc-meal', c.meal); set('pc-health', c.health);
    set('pc-plr', c.plr_annual); set('pc-other', c.other);
    document.getElementById('pc-regime').value = c.regime || '';
    document.getElementById('pc-note').value = c.note || '';
    box.innerHTML = d.current
      ? `Total considerado: <b>${brl(d.monthly_total)}</b>/mês${d.updated_at ? ` · atualizado em ${escHtml(fmtDay(d.updated_at))}` : ''}`
      : 'Ainda não preenchida: as vagas mostram salário e benefícios, mas não a comparação.';
  } catch (e) {
    box.textContent = 'Erro ao carregar: ' + e.message;
  }
}

async function savePayCurrent() {
  const body = {
    salary: _payNum('pc-salary') ?? 0, regime: document.getElementById('pc-regime').value,
    meal: _payNum('pc-meal') ?? 0, health: _payNum('pc-health') ?? 0,
    plr_annual: _payNum('pc-plr') ?? 0, other: _payNum('pc-other') ?? 0,
    note: document.getElementById('pc-note').value,
  };
  if (Object.values(body).some(v => Number.isNaN(v))) { toast('Use só números nos valores (ex.: 8500 ou 8.500,00).', 'error'); return; }
  if (!body.salary) { toast('Informe o seu salário.', 'error'); return; }
  const btn = document.getElementById('pc-save-btn');
  btn.disabled = true;
  try {
    const res = await api.put('/users/me/compensation', body);
    const json = await res.json().catch(() => ({}));
    if (!res.ok) throw new Error(json.error || json.message || 'Erro ao salvar.');
    toast('Remuneração atual salva. As vagas já comparam com ela.');
    loadPayCurrent();
  } catch (e) {
    toast(e.message, 'error');
  } finally {
    btn.disabled = false;
  }
}

async function deletePayCurrent() {
  if (!confirm('Apagar a sua remuneração atual? As vagas deixam de comparar.')) return;
  const res = await api.delete('/users/me/compensation');
  if (res.ok) { toast('Remuneração atual apagada.'); loadPayCurrent(); }
  else toast('Erro ao apagar.', 'error');
}
