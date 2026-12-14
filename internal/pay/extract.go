// Package pay lê salário e benefícios do texto de uma vaga e compara com a
// remuneração atual do usuário ("esta vaga compensa?").
//
// Sem IA e sem acesso a sites: só o texto que o JobPipeline já tem (a descrição lida
// da vaga ou colada pelo usuário). Quando o anúncio não traz salário, o usuário (ou uma
// ferramenta dele) grava uma estimativa com a fonte (Glassdoor, Indeed...): o servidor
// só monta os links das páginas de salário, como faz com as buscas do LinkedIn, porque
// esses sites proíbem acesso automatizado.
package pay

import (
	"html"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Tipos de benefício. Os que têm par na remuneração atual (VR/VA, saúde, PLR) entram
// na conta com o valor do usuário quando o anúncio cita o benefício sem valor.
const (
	KindMeal      = "vr_va"
	KindHealth    = "health"
	KindDental    = "dental"
	KindLife      = "life"
	KindPLR       = "plr"
	KindBonus     = "bonus"
	KindGym       = "gym"
	KindHomeOff   = "home_office"
	KindTransport = "transport"
	KindDaycare   = "daycare"
	KindEducation = "education"
	KindMental    = "mental"
	KindStock     = "stock"
	KindDayOff    = "day_off"
)

// Benefit é um benefício citado no anúncio. Monthly é o valor mensal quando o texto
// traz um (por dia × 22; por ano ÷ 12). Snippet é o trecho de onde saiu.
type Benefit struct {
	Kind    string   `json:"kind"`
	Label   string   `json:"label"`
	Monthly *float64 `json:"monthly,omitempty"`
	Snippet string   `json:"snippet,omitempty"`
}

// Salary é o salário mensal achado no anúncio: valor único (Min = Max), faixa, "até"
// (só Max) ou "a partir de" (só Min).
type Salary struct {
	Min     *float64 `json:"min,omitempty"`
	Max     *float64 `json:"max,omitempty"`
	Period  string   `json:"period,omitempty"` // "mes" | "hora" | "ano": como estava escrito
	Snippet string   `json:"snippet,omitempty"`
}

// Extracted é o que o texto do anúncio diz sobre remuneração.
type Extracted struct {
	Salary   *Salary   `json:"salary,omitempty"`
	Regime   string    `json:"regime,omitempty"` // "clt" | "pj" | "clt_pj" | ""
	Benefits []Benefit `json:"benefits,omitempty"`
}

// HoursPerMonth converte valor por hora em mensal (PJ por hora: 21 dias × 8 h).
const HoursPerMonth = 168

// WorkDaysPerMonth converte VR/VA por dia em mensal.
const WorkDaysPerMonth = 22

const flexLabel = "Cartão de benefícios flexíveis"

var benefitDefs = []struct {
	kind, label string
	re          *regexp.Regexp
}{
	// Cartão flexível antes de VR/VA: "Cartão Flash (alimentação, refeição...)" é um só.
	{KindMeal, flexLabel, regexp.MustCompile(`(?i)benef[ií]cios? flex[ií]ve(l|is)|cart[aã]o (de )?benef[ií]cios|multibenef[ií]cios|cart[aã]o (flash|caju|swile|alelo|vr|ifood)|(flash|caju|swile)\b`)},
	{KindMeal, "VR/VA", regexp.MustCompile(`(?i)vale[\s-]*(refei[cç][aã]o|alimenta[cç][aã]o)|\bv\.?r\.?\s*/\s*v\.?a\.?\b|\bvr\b|\bva\b|alimenta[cç][aã]o\s*(/|e|ou)\s*refei[cç][aã]o|refei[cç][aã]o\s*(/|e|ou)\s*alimenta[cç][aã]o|aux[ií]lio[\s-]*(alimenta[cç][aã]o|refei[cç][aã]o)|ticket (refei|alimenta)`)},
	{KindHealth, "Plano de saúde", regexp.MustCompile(`(?i)plano (de )?sa[uú]de|assist[eê]ncia m[eé]dica|conv[eê]nio m[eé]dico|seguro[\s-]sa[uú]de|plano m[eé]dico|sa[uú]de integral`)},
	{KindDental, "Plano odontológico", regexp.MustCompile(`(?i)odontol[oó]gic|plano dental|dental plan`)},
	{KindLife, "Seguro de vida", regexp.MustCompile(`(?i)seguro de vida|life insurance`)},
	{KindPLR, "PLR", regexp.MustCompile(`(?i)\bplr\b|\bppr\b|participa[cç][aã]o (nos|em|no) (lucros|resultados)|profit sharing`)},
	{KindBonus, "Bônus", regexp.MustCompile(`(?i)b[oô]nus (anual|semestral|por (desempenho|performance|metas?|resultados?)|de (desempenho|performance))|bonifica[cç][aã]o|annual bonus|performance bonus`)},
	{KindGym, "Gympass/Wellhub/TotalPass", regexp.MustCompile(`(?i)gympass|wellhub|totalpass|aux[ií]lio[\s-]academia`)},
	{KindHomeOff, "Auxílio home office", regexp.MustCompile(`(?i)aux[ií]lio[\s-]*(home[\s-]?office|remoto|internet|trabalho remoto)|ajuda de custo|home[\s-]office allowance|subs[ií]dio (de )?home[\s-]?office`)},
	{KindTransport, "Vale-transporte/mobilidade", regexp.MustCompile(`(?i)vale[\s-]*transporte|aux[ií]lio[\s-]*(combust[ií]vel|mobilidade|transporte)|vale[\s-]combust[ií]vel`)},
	{KindDaycare, "Auxílio-creche", regexp.MustCompile(`(?i)aux[ií]lio[\s-]*creche|aux[ií]lio[\s-]*bab[aá]`)},
	{KindEducation, "Educação/idiomas", regexp.MustCompile(`(?i)aux[ií]lio[\s-]*(educa[cç][aã]o|estudos?)|bolsas? de estudos?|incentivo (à|a) educa[cç][aã]o|aulas? de (ingl[eê]s|idiomas?)|curso de (ingl[eê]s|idiomas?)|education budget|l&d budget`)},
	{KindMental, "Saúde mental", regexp.MustCompile(`(?i)sa[uú]de mental|terapia|psic[oó]log|zenklub|vittude`)},
	{KindStock, "Ações/stock options", regexp.MustCompile(`(?i)stock options?|\brsu\b|plano de a[cç][oõ]es|partnership|equity`)},
	{KindDayOff, "Day off", regexp.MustCompile(`(?i)day[\s-]?off|folga (no|de) anivers[aá]rio`)},
}

// money: "R$ 8.000", "R$8.000,00", "R$ 8 mil", "R$ 8k", "R$ 53,41". O grupo 2 é o
// multiplicador ("mil"/"k").
var moneyRe = regexp.MustCompile(`(?i)R\$\s*(\d{1,3}(?:\.\d{3})+(?:,\d{1,2})?|\d+(?:,\d{1,2})?)\s*(mil\b|k\b)?`)

// Um segundo valor logo depois do primeiro forma faixa: "R$ 6.000 a R$ 8.000",
// "R$ 8k - 12k", "entre R$ 7 mil e 9 mil".
var rangeTailRe = regexp.MustCompile(`(?i)^\s*(?:a|at[eé]|-|–|—|e|to|\/)\s*(?:R\$\s*)?(\d{1,3}(?:\.\d{3})+(?:,\d{1,2})?|\d+(?:,\d{1,2})?)\s*(mil\b|k\b)?`)

// Palavras que dizem que o valor é salário (procuradas antes do valor, na mesma frase).
var salaryCtxRe = regexp.MustCompile(`(?i)sal[aá]ri|remunera[cç][aã]o|faixa|pagamento|salary|compensation|pr[oó][\s-]?labore|bolsa[\s-]aux|\bclt\b|\bpj\b|contrata[cç][aã]o|valor (mensal|da hora|hora)|por hora|/\s*h(ora)?\b|base pay|pay range`)

// Palavras que dizem que o valor NÃO é salário: benefício, pretensão do candidato,
// números da empresa.
var notSalaryRe = regexp.MustCompile(`(?i)vale|\bvr\b|\bva\b|aux[ií]lio|plano|cart[aã]o|cr[eé]dito|flash|caju|swile|alelo|gympass|wellhub|totalpass|indica[cç][aã]o|pretens[aã]o|faturamento|ativos|cust[oó]dia|investi|capta|rodada|valuation|receita|tpv|clientes|refei[cç]|alimenta[cç]|seguro|reembolso|budget|or[cç]amento|educa[cç]|creche|home office|internet|academia|b[oô]nus|plr`)

// Depois do valor: escala que mostra que não é salário ("R$ 1,1 trilhão").
var bigScaleRe = regexp.MustCompile(`(?i)^\s*(mi\b|bi\b|milh|bilh|trilh)`)

var hourRe = regexp.MustCompile(`(?i)^[^.;\n]{0,25}?(/\s*h(ora)?\b|por hora|\bhora\b|/h\b|per hour|hourly)`)
var yearRe = regexp.MustCompile(`(?i)^[^.;\n]{0,25}?(/\s*ano\b|por ano|anual|ao ano|per year|annual|a\.a\.)`)
var dayRe = regexp.MustCompile(`(?i)^[^.;\n]{0,20}?(/\s*dia\b|por dia|ao dia|di[aá]ri[oa]|per day)`)

var cltRe = regexp.MustCompile(`(?i)\bclt\b|carteira assinada|regime celetista`)
var pjRe = regexp.MustCompile(`(?i)\bpj\b|pessoa jur[ií]dica|contrato pj|prestador de servi[cç]o`)

var tagRe = regexp.MustCompile(`<[^>]+>`)
var segSplitRe = regexp.MustCompile(`[\n;•·▪●◦|]+|\.\s+|\s-\s|[\x{1F300}-\x{1FAFF}\x{2600}-\x{27BF}]`)

// Clean tira HTML e entidades e normaliza espaços (o catálogo guarda parte das
// descrições com "&nbsp;" e tags).
func Clean(text string) string {
	t := tagRe.ReplaceAllString(text, "\n")
	t = html.UnescapeString(t)
	t = strings.ReplaceAll(t, " ", " ")
	lines := strings.Split(t, "\n")
	for i, l := range lines {
		lines[i] = strings.Join(strings.Fields(l), " ")
	}
	return strings.Join(lines, "\n")
}

// parseBRL lê "8.000,00" / "8000" / "53,41" com multiplicador "mil"/"k".
func parseBRL(num, mult string) (float64, bool) {
	s := strings.ReplaceAll(num, ".", "")
	s = strings.ReplaceAll(s, ",", ".")
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, false
	}
	if m := strings.ToLower(mult); m == "mil" || m == "k" {
		v *= 1000
	}
	return v, true
}

func ptr(v float64) *float64 { return &v }

func round2(v float64) float64 { return math.Round(v*100) / 100 }

// sentenceStart: começo da frase/linha onde está o valor (o contexto do salário não
// atravessa linhas).
func sentenceStart(text string, i int) int {
	j := strings.LastIndexAny(text[:i], "\n;•")
	if j < 0 {
		return 0
	}
	return j + 1
}

func snippetAround(text string, start, end int) string {
	a := max(sentenceStart(text, start), start-70)
	b := min(len(text), end+40)
	if k := strings.IndexAny(text[end:b], "\n;"); k >= 0 {
		b = end + k
	}
	// Não corta no meio de um caractere UTF-8.
	for a > 0 && a < len(text) && !isRuneStart(text[a]) {
		a--
	}
	for b < len(text) && !isRuneStart(text[b]) {
		b++
	}
	return strings.TrimSpace(text[a:b])
}

func isRuneStart(b byte) bool { return b&0xC0 != 0x80 }

// Extract lê salário, regime e benefícios do texto da vaga.
func Extract(text string) Extracted {
	t := Clean(text)
	var out Extracted
	out.Salary = findSalary(t)
	out.Regime = findRegime(t)
	out.Benefits = findBenefits(t)
	return out
}

func findRegime(t string) string {
	clt, pj := cltRe.MatchString(t), pjRe.MatchString(t)
	switch {
	case clt && pj:
		return "clt_pj"
	case clt:
		return "clt"
	case pj:
		return "pj"
	}
	return ""
}

func findSalary(t string) *Salary {
	for _, m := range moneyRe.FindAllStringSubmatchIndex(t, -1) {
		start, end := m[0], m[1]
		v, ok := parseBRL(t[m[2]:m[3]], sub(t, m, 2))
		if !ok {
			continue
		}
		after := t[end:]
		if bigScaleRe.MatchString(after) {
			continue
		}
		// Contexto: da frase até o valor, no máximo 80 caracteres antes.
		ctxStart := max(sentenceStart(t, start), start-80)
		before := t[ctxStart:start]
		if !salaryCtxRe.MatchString(before) || notSalaryRe.MatchString(before) {
			continue
		}
		// Segundo valor = faixa.
		hi := v
		rangeEnd := end
		if r := rangeTailRe.FindStringSubmatchIndex(after); r != nil {
			if v2, ok := parseBRL(after[r[2]:r[3]], sub(after, r, 2)); ok {
				// "R$ 8 - 12 mil": o multiplicador do segundo vale para o primeiro.
				if sub(t, m, 2) == "" && sub(after, r, 2) != "" && v < 1000 {
					v *= 1000
				}
				if v2 >= v {
					hi = v2
					rangeEnd = end + r[1]
				}
			}
		}
		tail := t[rangeEnd:]
		period := "mes"
		switch {
		case hourRe.MatchString(tail) || hourRe.MatchString(before[max(0, len(before)-25):]):
			period = "hora"
		case yearRe.MatchString(tail):
			period = "ano"
		}
		lo, up := v, hi
		switch period {
		case "hora":
			lo, up = lo*HoursPerMonth, up*HoursPerMonth
		case "ano":
			lo, up = lo/12, up/12
		}
		// Fora do que um salário mensal costuma ser: valor de outra coisa.
		if lo < 1000 || up > 150000 {
			continue
		}
		s := &Salary{Period: period, Snippet: snippetAround(t, start, rangeEnd)}
		lowerBefore := strings.ToLower(before)
		switch {
		case hi != v:
			s.Min, s.Max = ptr(round2(lo)), ptr(round2(up))
		case strings.Contains(lowerBefore, "até") || strings.Contains(lowerBefore, "up to"):
			s.Max = ptr(round2(up))
		case strings.Contains(lowerBefore, "a partir de") || strings.Contains(lowerBefore, "mínimo") || strings.Contains(lowerBefore, "from "):
			s.Min = ptr(round2(lo))
		default:
			s.Min, s.Max = ptr(round2(lo)), ptr(round2(up))
		}
		return s
	}
	return nil
}

func sub(s string, m []int, g int) string {
	if 2*g+1 >= len(m) || m[2*g] < 0 {
		return ""
	}
	return s[m[2*g]:m[2*g+1]]
}

// findBenefits: cada trecho (linha, item de lista, frase) é atribuído ao primeiro
// benefício que ele cita; o valor em R$ do mesmo trecho vira o valor do benefício.
func findBenefits(t string) []Benefit {
	type agg struct {
		b      Benefit
		values map[string]float64 // VR/VA: vr, va e combinado somam diferente
		order  int
	}
	found := map[string]*agg{}
	order := 0
	for _, seg := range segSplitRe.Split(t, -1) {
		seg = strings.TrimSpace(seg)
		if seg == "" || len(seg) > 400 {
			continue
		}
		// Bônus por indicação não é remuneração.
		if referralRe.MatchString(seg) && !referralOKRe.MatchString(seg) {
			continue
		}
		// Até dois benefícios por trecho ("VR e VA", "Plano de saúde e odontológico"),
		// na ordem em que aparecem; o valor do trecho fica com o primeiro.
		type hit struct {
			def int
			pos int
			end int
		}
		var hits []hit
		for i, d := range benefitDefs {
			if loc := d.re.FindStringIndex(seg); loc != nil {
				hits = append(hits, hit{i, loc[0], loc[1]})
			}
		}
		sort.SliceStable(hits, func(i, j int) bool { return hits[i].pos < hits[j].pos })
		seen := map[string]bool{}
		claimed := 0
		for _, h := range hits {
			d := benefitDefs[h.def]
			if seen[d.kind] {
				continue
			}
			seen[d.kind] = true
			a, ok := found[d.kind]
			if !ok {
				a = &agg{b: Benefit{Kind: d.kind, Label: d.label}, values: map[string]float64{}, order: order}
				order++
				found[d.kind] = a
			} else if d.kind == KindMeal && d.label == flexLabel {
				a.b.Label = d.label
			}
			if claimed == 0 {
				annual := d.kind == KindPLR || d.kind == KindBonus
				if v, ok := benefitValue(seg, annual); ok {
					key := "x"
					if d.kind == KindMeal {
						key = "combo"
						if d.label != flexLabel {
							key = mealKey(seg[h.pos:h.end])
						}
					}
					if v > a.values[key] {
						a.values[key] = v
					}
					if a.b.Snippet == "" {
						a.b.Snippet = seg
					}
				}
			}
			claimed++
			if claimed == 2 {
				break
			}
		}
	}
	out := make([]Benefit, 0, len(found))
	for _, a := range found {
		if len(a.values) > 0 {
			total := 0.0
			if a.b.Kind == KindMeal {
				// VR + VA separados somam; um valor combinado (cartão, "VR/VA") vale
				// sozinho, a não ser que a soma dos separados seja maior.
				total = max(a.values["combo"], a.values["vr"]+a.values["va"])
			} else {
				for _, v := range a.values {
					total = max(total, v)
				}
			}
			if total > 0 {
				a.b.Monthly = ptr(round2(total))
			}
		}
		out = append(out, a.b)
	}
	sort.SliceStable(out, func(i, j int) bool { return found[out[i].Kind].order < found[out[j].Kind].order })
	return out
}

var referralRe = regexp.MustCompile(`(?i)indica[cç][aã]o`)
var referralOKRe = regexp.MustCompile(`(?i)vale|plano|plr`)

var vrOnlyRe = regexp.MustCompile(`(?i)^(vale[\s-]*refei[cç][aã]o|\bvr\b|aux[ií]lio[\s-]*refei)`)
var vaOnlyRe = regexp.MustCompile(`(?i)^(vale[\s-]*alimenta[cç][aã]o|\bva\b|aux[ií]lio[\s-]*alimenta)`)

func mealKey(match string) string {
	switch {
	case vrOnlyRe.MatchString(match):
		return "vr"
	case vaOnlyRe.MatchString(match):
		return "va"
	}
	return "combo"
}

// benefitValue: o primeiro valor em R$ no trecho, mensal. "R$ 50 por dia" × 22;
// "/ano" ÷ 12. PLR e bônus sem período são anuais. Valores fora do razoável (milhões,
// > R$ 20 mil/mês) são ignorados.
func benefitValue(seg string, annualByDefault bool) (float64, bool) {
	m := moneyRe.FindStringSubmatchIndex(seg)
	if m == nil {
		return 0, false
	}
	v, ok := parseBRL(seg[m[2]:m[3]], sub(seg, m, 2))
	if !ok || v <= 0 {
		return 0, false
	}
	tail := seg[m[1]:]
	if bigScaleRe.MatchString(tail) {
		return 0, false
	}
	switch {
	case dayRe.MatchString(tail):
		v *= WorkDaysPerMonth
	case yearRe.MatchString(tail), annualByDefault:
		v /= 12
	}
	if v > 20000 {
		return 0, false
	}
	return v, true
}
