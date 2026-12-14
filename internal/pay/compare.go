package pay

import (
	"errors"
	"math"
	"net/url"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Current é a remuneração de hoje, preenchida pelo usuário. Valores mensais em R$,
// menos a PLR/bônus, que é anual.
type Current struct {
	Salary    float64 `json:"salary"`
	Regime    string  `json:"regime"`     // "clt" | "pj" | ""
	Meal      float64 `json:"meal"`       // VR/VA (ou cartão flexível) por mês
	Health    float64 `json:"health"`     // quanto custaria o plano de saúde/odonto por fora, por mês
	PLRAnnual float64 `json:"plr_annual"` // PLR/bônus por ano
	Other     float64 `json:"other"`      // outros benefícios em dinheiro por mês (home office, academia...)
	Note      string  `json:"note,omitempty"`
}

// Estimate é o salário (e benefícios, se souber) que o usuário grava para uma vaga cujo
// anúncio não traz o valor, com a fonte: Glassdoor, Indeed, Levels.fyi, recrutador...
// Estimated=false quando o valor veio da própria empresa (anúncio que o leitor não
// entendeu, conversa com o recrutador).
type Estimate struct {
	SalaryMin *float64 `json:"salary_min,omitempty"`
	SalaryMax *float64 `json:"salary_max,omitempty"`
	Regime    string   `json:"regime,omitempty"`
	Meal      *float64 `json:"meal,omitempty"`
	Health    *float64 `json:"health,omitempty"`
	PLRAnnual *float64 `json:"plr_annual,omitempty"`
	Other     *float64 `json:"other,omitempty"`
	Source    string   `json:"source,omitempty"`
	SourceURL string   `json:"source_url,omitempty"`
	Note      string   `json:"note,omitempty"`
	Estimated bool     `json:"estimated"`
	UpdatedAt string   `json:"updated_at,omitempty"`
}

const (
	maxMoney   = 1_000_000
	maxTextLen = 300
)

var ErrInvalid = errors.New("valores inválidos")

func validMoney(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v >= 0 && v <= maxMoney
}

func cleanRegime(r string) (string, bool) {
	switch r = strings.ToLower(strings.TrimSpace(r)); r {
	case "", "clt", "pj":
		return r, true
	}
	return "", false
}

func cleanText(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > n {
		s = string(r[:n])
	}
	return s
}

// Clean valida a remuneração atual.
func (c Current) Clean() (Current, error) {
	for _, v := range []float64{c.Salary, c.Meal, c.Health, c.PLRAnnual, c.Other} {
		if !validMoney(v) {
			return c, errors.New("valores devem ficar entre 0 e 1.000.000")
		}
	}
	r, ok := cleanRegime(c.Regime)
	if !ok {
		return c, errors.New("regime deve ser CLT ou PJ")
	}
	c.Regime = r
	c.Note = cleanText(c.Note, maxTextLen)
	return c, nil
}

// MonthlyTotal: salário + benefícios do mês + PLR/bônus ÷ 12.
func (c Current) MonthlyTotal() float64 {
	return round2(c.Salary + c.Meal + c.Health + c.Other + c.PLRAnnual/12)
}

// Set: o usuário preencheu pelo menos o salário.
func (c Current) Set() bool { return c.Salary > 0 }

// Clean valida a estimativa de uma vaga.
func (e Estimate) Clean() (Estimate, error) {
	for _, p := range []*float64{e.SalaryMin, e.SalaryMax, e.Meal, e.Health, e.PLRAnnual, e.Other} {
		if p != nil && !validMoney(*p) {
			return e, errors.New("valores devem ficar entre 0 e 1.000.000")
		}
	}
	if e.SalaryMin == nil && e.SalaryMax == nil {
		return e, errors.New("informe o salário (mínimo, máximo ou os dois)")
	}
	if e.SalaryMin != nil && e.SalaryMax != nil && *e.SalaryMin > *e.SalaryMax {
		e.SalaryMin, e.SalaryMax = e.SalaryMax, e.SalaryMin
	}
	r, ok := cleanRegime(e.Regime)
	if !ok {
		return e, errors.New("regime deve ser CLT ou PJ")
	}
	e.Regime = r
	e.Source = cleanText(e.Source, 80)
	e.Note = cleanText(e.Note, maxTextLen)
	e.SourceURL = strings.TrimSpace(e.SourceURL)
	if e.SourceURL != "" {
		u, err := url.Parse(e.SourceURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || len(e.SourceURL) > 1000 {
			return e, errors.New("o link da fonte deve começar com http:// ou https://")
		}
	}
	return e, nil
}

// Line é uma parcela da conta da vaga, para a tela mostrar de onde veio cada real.
type Line struct {
	Label   string  `json:"label"`
	Monthly float64 `json:"monthly"`
	// Origin: "anuncio" (valor escrito no anúncio), "estimativa" (gravada pelo usuário,
	// com fonte) ou "seu_valor" (o anúncio cita o benefício sem valor: entra o valor que
	// você tem hoje, como aproximação).
	Origin string `json:"origin"`
}

// Evaluation é a resposta de "esta vaga compensa?".
type Evaluation struct {
	// SalarySource: "anuncio", "estimativa" ou "" (sem salário).
	SalarySource string    `json:"salary_source"`
	SalaryMin    *float64  `json:"salary_min,omitempty"`
	SalaryMax    *float64  `json:"salary_max,omitempty"`
	SalaryNote   string    `json:"salary_note,omitempty"` // trecho do anúncio ou fonte da estimativa
	Regime       string    `json:"regime,omitempty"`
	Benefits     []Benefit `json:"benefits"`
	Lines        []Line    `json:"lines"`
	// Faixa do total mensal da vaga (salário + benefícios com valor).
	TotalMin *float64 `json:"total_min,omitempty"`
	TotalMax *float64 `json:"total_max,omitempty"`
	// Remuneração atual (total mensal) e o veredito: "acima", "abaixo", "na_faixa",
	// "sem_salario" (vaga sem salário nem estimativa) ou "sem_atual" (você não
	// preencheu a sua).
	Current    *float64  `json:"current,omitempty"`
	Verdict    string    `json:"verdict"`
	DiffPct    *float64  `json:"diff_pct,omitempty"` // meio da faixa da vaga × atual, em %
	Estimated  bool      `json:"estimated"`          // alguma parte do total é estimada
	RegimeWarn string    `json:"regime_warning,omitempty"`
	Estimate   *Estimate `json:"estimate,omitempty"`
	Research   []Link    `json:"research,omitempty"`
}

// Evaluate junta o anúncio (ex), a estimativa gravada (est, pode ser nil) e a
// remuneração atual (cur, pode ser nil) num veredito.
//
// O salário do anúncio vale mais que a estimativa. Benefício com valor no anúncio entra
// com esse valor; a estimativa preenche os que faltam; benefício citado sem valor que
// você também tem (VR/VA, saúde, PLR) entra com o seu valor de hoje, marcado.
func Evaluate(ex Extracted, est *Estimate, cur *Current) Evaluation {
	ev := Evaluation{Benefits: ex.Benefits, Regime: ex.Regime, Estimate: est}
	if ev.Benefits == nil {
		ev.Benefits = []Benefit{}
	}
	ev.Lines = []Line{}
	if ex.Salary != nil {
		ev.SalarySource, ev.SalaryMin, ev.SalaryMax, ev.SalaryNote = "anuncio", ex.Salary.Min, ex.Salary.Max, ex.Salary.Snippet
	} else if est != nil {
		ev.SalarySource, ev.SalaryMin, ev.SalaryMax = "estimativa", est.SalaryMin, est.SalaryMax
		ev.SalaryNote = est.Source
		ev.Estimated = est.Estimated
		if !est.Estimated {
			ev.SalarySource = "informado"
		}
	}
	if ev.Regime == "" && est != nil {
		ev.Regime = est.Regime
	}

	estOrigin := "estimativa"
	if est != nil && !est.Estimated {
		estOrigin = "informado"
	}
	byKind := map[string]Benefit{}
	for _, b := range ex.Benefits {
		byKind[b.Kind] = b
	}
	extra := 0.0
	add := func(label string, v float64, origin string) {
		if v <= 0 {
			return
		}
		ev.Lines = append(ev.Lines, Line{Label: label, Monthly: round2(v), Origin: origin})
		extra += v
		if origin != "anuncio" && origin != "informado" {
			ev.Estimated = true
		}
	}
	// Benefícios com par na remuneração atual: anúncio > estimativa > seu valor.
	paired := []struct {
		kinds []string
		label string
		est   *float64
		mine  float64
	}{
		{[]string{KindMeal}, "VR/VA", estPtr(est, func(e *Estimate) *float64 { return e.Meal }), curVal(cur, func(c *Current) float64 { return c.Meal })},
		{[]string{KindHealth, KindDental}, "Plano de saúde", estPtr(est, func(e *Estimate) *float64 { return e.Health }), curVal(cur, func(c *Current) float64 { return c.Health })},
		{[]string{KindPLR, KindBonus}, "PLR/bônus (÷ 12)", divPtr(estPtr(est, func(e *Estimate) *float64 { return e.PLRAnnual }), 12), curVal(cur, func(c *Current) float64 { return c.PLRAnnual / 12 })},
	}
	used := map[string]bool{}
	for _, p := range paired {
		var cited *Benefit
		var adValue float64
		for _, k := range p.kinds {
			if b, ok := byKind[k]; ok {
				used[k] = true
				if cited == nil {
					bb := b
					cited = &bb
				}
				if b.Monthly != nil {
					adValue += *b.Monthly
				}
			}
		}
		switch {
		case adValue > 0:
			add(cited.Label, adValue, "anuncio")
		case p.est != nil:
			add(p.label, *p.est, estOrigin)
		case cited != nil && p.mine > 0:
			add(cited.Label, p.mine, "seu_valor")
		}
	}
	// Demais benefícios: só entram com valor escrito no anúncio.
	for _, b := range ex.Benefits {
		if used[b.Kind] || b.Monthly == nil {
			continue
		}
		add(b.Label, *b.Monthly, "anuncio")
	}
	if est != nil && est.Other != nil {
		add("Outros benefícios", *est.Other, estOrigin)
	}

	if ev.SalaryMin != nil || ev.SalaryMax != nil {
		lo, hi := ev.SalaryMin, ev.SalaryMax
		if lo == nil {
			lo = hi
		}
		if hi == nil {
			hi = lo
		}
		ev.TotalMin, ev.TotalMax = ptr(round2(*lo+extra)), ptr(round2(*hi+extra))
	}

	switch {
	case cur == nil || !cur.Set():
		ev.Verdict = "sem_atual"
	case ev.TotalMin == nil:
		ev.Verdict = "sem_salario"
		ev.Current = ptr(cur.MonthlyTotal())
	default:
		c := cur.MonthlyTotal()
		ev.Current = ptr(c)
		// "Até R$ X" sem mínimo: o teto é o que se sabe; "a partir de" sem máximo, o piso.
		lo, hi := *ev.TotalMin, *ev.TotalMax
		switch {
		case hi < c:
			ev.Verdict = "abaixo"
		case lo >= c:
			ev.Verdict = "acima"
		default:
			ev.Verdict = "na_faixa"
		}
		if c > 0 {
			ev.DiffPct = ptr(math.Round(((lo+hi)/2-c)/c*1000) / 10)
		}
	}
	if cur != nil && cur.Set() && cur.Regime != "" && ev.Regime != "" && ev.Regime != "clt_pj" && cur.Regime != ev.Regime {
		if cur.Regime == "clt" {
			ev.RegimeWarn = "Você é CLT e a vaga é PJ: no PJ não há 13º, férias pagas nem FGTS, e há impostos e contador. Um PJ costuma precisar de uns 30–40% a mais para empatar."
		} else {
			ev.RegimeWarn = "Você é PJ e a vaga é CLT: o CLT soma 13º, 1/3 de férias e FGTS (cerca de 20% a mais no ano), mas desconta INSS e IR na fonte."
		}
	}
	return ev
}

func estPtr(e *Estimate, f func(*Estimate) *float64) *float64 {
	if e == nil {
		return nil
	}
	return f(e)
}

func curVal(c *Current, f func(*Current) float64) float64 {
	if c == nil {
		return 0
	}
	return f(c)
}

func divPtr(p *float64, d float64) *float64 {
	if p == nil {
		return nil
	}
	return ptr(*p / d)
}

// Link é uma página de salários para pesquisar a faixa da vaga. O servidor não abre
// essas páginas (os termos de Glassdoor e Indeed proíbem acesso automatizado): quem abre
// é o usuário, no navegador.
type Link struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}

// ResearchLinks monta os links de pesquisa de salário para o cargo e a empresa.
func ResearchLinks(title, company string) []Link {
	role := roleQuery(title)
	var out []Link
	if role != "" {
		slug := slugify(role)
		out = append(out,
			Link{"Glassdoor: salários de " + role, "https://www.glassdoor.com.br/Sal%C3%A1rios/" + slug + "-sal%C3%A1rio-SRCH_KO0," + strconv.Itoa(len(slug)) + ".htm"},
			Link{"Indeed: salários de " + indeedRoleLabel(title), "https://br.indeed.com/career/" + indeedRole(title) + "/salaries"},
		)
	}
	if c := cleanCompany(company); c != "" {
		out = append(out,
			Link{"Indeed: salários na " + c, "https://br.indeed.com/cmp/" + url.PathEscape(strings.ReplaceAll(c, " ", "-")) + "/salaries"},
			Link{"Glassdoor: avaliações e salários da " + c, "https://www.glassdoor.com.br/Search/results.htm?keyword=" + url.QueryEscape(c)},
		)
		if role != "" {
			out = append(out, Link{"Buscar \"salário " + role + " " + c + "\"", "https://www.google.com/search?q=" + url.QueryEscape("salário "+role+" "+c)})
		}
	}
	return out
}

var roleNoise = map[string]bool{
	"remoto": true, "remota": true, "home": true, "office": true, "hibrido": true, "híbrido": true, "presencial": true,
	"vaga": true, "100%": true, "|": true, "-": true, "–": true, "(a)": true, "pessoa": true,
	"brasil": true, "brazil": true, "remote": true, "lang": true,
}

// roleQuery: o título sem modalidade, local e o que vem entre parênteses ou depois de
// "|", em minúsculas. "DESENVOLVEDOR BACKEND GOLANG AWS PLENO (Decision)" →
// "desenvolvedor backend golang aws pleno".
func roleQuery(title string) string {
	t := title
	if i := strings.IndexAny(t, "|("); i > 0 {
		t = t[:i]
	}
	t = strings.ToLower(t)
	t = strings.ReplaceAll(t, "/", " ")
	var words []string
	for _, w := range strings.Fields(t) {
		if roleNoise[w] {
			continue
		}
		words = append(words, w)
	}
	return strings.Join(words, " ")
}

func cleanCompany(c string) string {
	c = strings.TrimSpace(c)
	if i := strings.Index(c, " - "); i > 0 { // "Stone - Linkedin"
		c = c[:i]
	}
	return c
}

func fold(s string) string {
	var b strings.Builder
	for _, r := range norm.NFD.String(s) {
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func slugify(s string) string {
	s = fold(strings.ToLower(s))
	var b strings.Builder
	dash := false
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			dash = false
		} else if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	return strings.Trim(b.String(), "-")
}

// O Indeed tem páginas de salário por ocupação, sem nível nem tecnologia.
func indeedRole(title string) string {
	t := fold(strings.ToLower(title))
	switch {
	case strings.Contains(t, "full") && strings.Contains(t, "stack"):
		return "desenvolvedor-full-stack"
	case strings.Contains(t, "back"):
		return "desenvolvedor-back-end"
	case strings.Contains(t, "front"):
		return "desenvolvedor-front-end"
	case strings.Contains(t, "mobile") || strings.Contains(t, "android") || strings.Contains(t, "ios"):
		return "desenvolvedor-mobile"
	case strings.Contains(t, "devops") || strings.Contains(t, "sre"):
		return "engenheiro-devops"
	case strings.Contains(t, "dados") || strings.Contains(t, "data"):
		return "engenheiro-de-dados"
	case strings.Contains(t, "engineer") || strings.Contains(t, "engenheir"):
		return "engenheiro-de-software"
	}
	return "desenvolvedor-de-software"
}

func indeedRoleLabel(title string) string {
	return strings.ReplaceAll(indeedRole(title), "-", " ")
}
