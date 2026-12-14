package pay

import (
	"strings"
	"testing"
)

func f(v float64) *float64 { return &v }

func eqp(p *float64, v float64) bool { return p != nil && *p == v }

func kinds(bs []Benefit) map[string]Benefit {
	m := map[string]Benefit{}
	for _, b := range bs {
		m[b.Kind] = b
	}
	return m
}

func TestExtractSalaryRange(t *testing.T) {
	cases := []struct {
		name     string
		text     string
		min, max float64 // 0 = nil
	}{
		{"faixa com centavos", "Faixa salarial: R$ 6.000,00 a R$ 8.000,00\nSobre a empresa", 6000, 8000},
		{"pj valor único", "Remuneração PJ: R$ 5.198,00\nCaju (vale alimentação): R$ 1.424,50", 5198, 5198},
		{"a partir de", "Salário: a partir de R$ 5.000,00 + comissão", 5000, 0},
		{"até", "Salário de até R$ 12.000", 0, 12000},
		{"mil e k", "Remuneração: entre R$ 8 mil e 11 mil, CLT", 8000, 11000},
		{"k com traço", "Salary range: R$ 9k - 12k por mês", 9000, 12000},
		{"por hora", "Contratação PJ, R$ 40 por hora de desenvolvimento", 6720, 6720},
		{"anual", "Remuneração: R$ 180.000 por ano", 15000, 15000},
		{"indeed pagamento", "Pagamento: R$ 7.500,00 - R$ 10.000,00 por mês", 7500, 10000},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := Extract(c.text).Salary
			if s == nil {
				t.Fatalf("salário não achado em %q", c.text)
			}
			if (c.min == 0) != (s.Min == nil) || (c.min != 0 && *s.Min != c.min) {
				t.Errorf("min = %v, quer %v", s.Min, c.min)
			}
			if (c.max == 0) != (s.Max == nil) || (c.max != 0 && *s.Max != c.max) {
				t.Errorf("max = %v, quer %v", s.Max, c.max)
			}
		})
	}
}

func TestExtractIgnoresNonSalaryMoney(t *testing.T) {
	texts := []string{
		"Vale Alimentação/Refeição: R$ 1.300 mensais no cartão flexível",
		"Com mais de 4,6 milhões de clientes ativos e um valor superior a R$ 1,1 trilhão de ativos sob custódia",
		"We're also investing R$ 2 billion in technology",
		"Pretensão salarial (CLT) R$ Informe um valor mensal. R$ 8.000",
		"Bônus por indicação de talentos - R$ 2.000,00 por contratação",
		"A dedicated annual L&D budget of R$ 10,000 for education",
		"Auxílio creche de até R$600 (para mães com filhos até 4 anos).",
	}
	for _, tx := range texts {
		if s := Extract(tx).Salary; s != nil {
			t.Errorf("%q: achou salário %+v", tx, s)
		}
	}
}

func TestExtractBenefits(t *testing.T) {
	text := `Benefícios
- Vale Refeição: R$748,00 mensal;
- Vale Alimentação de R$ 851,23 mensais
- Plano de Saúde Unimed (empresa paga 100%)
- Assistência odontológica
- PLR
- Gympass
- Auxílio home office: R$ 149,00/Mês
- Bônus por indicação de talentos - R$ 2.000,00 por contratação`
	got := kinds(Extract(text).Benefits)
	meal, ok := got[KindMeal]
	if !ok || !eqp(meal.Monthly, 1599.23) {
		t.Errorf("VR+VA = %+v, quer 1599.23", meal)
	}
	for _, k := range []string{KindHealth, KindDental, KindPLR, KindGym} {
		if _, ok := got[k]; !ok {
			t.Errorf("faltou %s", k)
		}
	}
	if b := got[KindHomeOff]; !eqp(b.Monthly, 149) {
		t.Errorf("home office = %+v", b)
	}
	if _, ok := got[KindBonus]; ok {
		t.Error("bônus por indicação virou benefício")
	}
}

func TestExtractPerDayAndFlexCard(t *testing.T) {
	got := kinds(Extract("vale refeição/alimentação de R$ 50 por dia; assistência médica bradesco").Benefits)
	if b := got[KindMeal]; !eqp(b.Monthly, 1100) {
		t.Errorf("VR por dia = %+v, quer 1100", b)
	}
	got = kinds(Extract("Benefícios Conexa: CartãoCAJU, crédito de R$ 1.059,00 ao mês distribuídos entre Refeição, Alimentação, Mobilidade").Benefits)
	if b := got[KindMeal]; !eqp(b.Monthly, 1059) {
		t.Errorf("cartão flexível = %+v, quer 1059", b)
	}
}

func TestExtractHTMLAndRegime(t *testing.T) {
	ex := Extract("<p>Alimentação/Refeição:&nbsp;R$ 1.100,00/mês creditado no cartão Flash</p><p>Contrato CLT</p>")
	if ex.Regime != "clt" {
		t.Errorf("regime = %q", ex.Regime)
	}
	if b := kinds(ex.Benefits)[KindMeal]; !eqp(b.Monthly, 1100) {
		t.Errorf("VR/VA = %+v", b)
	}
	if Extract("Contratação CLT ou PJ").Regime != "clt_pj" {
		t.Error("CLT ou PJ")
	}
}

// As vagas de teste da triagem de 13/12/2026.
func TestTriagemVagas(t *testing.T) {
	// Stone (Indeed): só a lista de benefícios, sem salário.
	stone := Extract(`Software Engineer Pleno GO
Benefícios:
  - Vale-transporte
  - Assistência médica
  - Vale-alimentação
  - Vale-refeição
  - Assistência odontológica
  - Seguro de vida
  - Auxílio-creche
  - Trabalho remoto
  - Participação nos lucros
  - Auxílio-combustível`)
	if stone.Salary != nil {
		t.Errorf("Stone: salário inventado %+v", stone.Salary)
	}
	got := kinds(stone.Benefits)
	for _, k := range []string{KindMeal, KindHealth, KindDental, KindLife, KindDaycare, KindPLR, KindTransport} {
		if _, ok := got[k]; !ok {
			t.Errorf("Stone: faltou %s", k)
		}
	}
	// Premiersoft (site oficial): CLT, sem salário; o único R$ é o bônus de indicação.
	prem := Extract(`Contrato CLT · Remoto · Todo o Brasil
Benefícios
Cartão de benefícios flexíveis via Flash (alimentação, mobilidade, qualidade de vida e muito mais)
Plano de Saúde Unimed
Convênio com clínica de saúde mental
TotalPass
Gifts via Flash (birthday gift e time in company gift)
Bônus por indicação de talentos - R$ 2.000,00 por contratação
Aulas de inglês gratuitas
Pretensão salarial (CLT) R$ Informe um valor mensal.`)
	if prem.Salary != nil || prem.Regime != "clt" {
		t.Errorf("Premiersoft: salário %+v regime %q", prem.Salary, prem.Regime)
	}
	got = kinds(prem.Benefits)
	if b := got[KindMeal]; b.Monthly != nil || b.Label != "Cartão de benefícios flexíveis" {
		t.Errorf("Premiersoft: cartão = %+v", b)
	}
	for _, k := range []string{KindHealth, KindMental, KindGym, KindEducation} {
		if _, ok := got[k]; !ok {
			t.Errorf("Premiersoft: faltou %s", k)
		}
	}
}

func TestEvaluate(t *testing.T) {
	cur := &Current{Salary: 7000, Regime: "clt", Meal: 900, Health: 500, PLRAnnual: 6000}
	if cur.MonthlyTotal() != 8900 {
		t.Fatalf("total atual = %v", cur.MonthlyTotal())
	}
	// Salário no anúncio + VR com valor + plano sem valor (entra o seu).
	ex := Extract("Faixa salarial: R$ 8.000 a R$ 10.000\nVale refeição R$ 1.000 por mês\nPlano de saúde")
	ev := Evaluate(ex, nil, cur)
	if ev.SalarySource != "anuncio" || !eqp(ev.TotalMin, 9500) || !eqp(ev.TotalMax, 11500) {
		t.Fatalf("total = %v–%v (%s)", ev.TotalMin, ev.TotalMax, ev.SalarySource)
	}
	if ev.Verdict != "acima" || !ev.Estimated {
		t.Errorf("veredito = %s estimated=%v", ev.Verdict, ev.Estimated)
	}
	// Sem salário e sem estimativa.
	ev = Evaluate(Extract("Plano de saúde"), nil, cur)
	if ev.Verdict != "sem_salario" || ev.TotalMin != nil {
		t.Errorf("sem salário: %+v", ev)
	}
	// Estimativa abaixo.
	est := &Estimate{SalaryMin: f(5000), SalaryMax: f(7000), Source: "Glassdoor", Estimated: true}
	ev = Evaluate(Extract("Vale-refeição\nAssistência médica"), est, cur)
	// 5000..7000 + VR (seu 900) + saúde (seu 500) = 6400..8400 < 8900
	if ev.SalarySource != "estimativa" || ev.Verdict != "abaixo" || !eqp(ev.TotalMax, 8400) {
		t.Errorf("estimativa: %s %s %v", ev.SalarySource, ev.Verdict, ev.TotalMax)
	}
	// Na faixa.
	est = &Estimate{SalaryMin: f(7000), SalaryMax: f(9000), Estimated: true}
	if ev = Evaluate(Extracted{}, est, cur); ev.Verdict != "na_faixa" {
		t.Errorf("na faixa: %s", ev.Verdict)
	}
	// Sem remuneração atual.
	if ev = Evaluate(ex, nil, nil); ev.Verdict != "sem_atual" {
		t.Errorf("sem atual: %s", ev.Verdict)
	}
	// Regimes diferentes avisam.
	pj := Extract("Contratação PJ. Remuneração: R$ 12.000")
	if ev = Evaluate(pj, nil, cur); ev.RegimeWarn == "" {
		t.Error("sem aviso de regime")
	}
}

func TestEstimateClean(t *testing.T) {
	if _, err := (Estimate{}).Clean(); err == nil {
		t.Error("estimativa sem salário passou")
	}
	if _, err := (Estimate{SalaryMin: f(1), SourceURL: "javascript:alert(1)"}).Clean(); err == nil {
		t.Error("link javascript: passou")
	}
	e, err := (Estimate{SalaryMin: f(9000), SalaryMax: f(7000), Regime: "CLT"}).Clean()
	if err != nil || *e.SalaryMin != 7000 || e.Regime != "clt" {
		t.Errorf("clean = %+v %v", e, err)
	}
	if _, err := (Current{Salary: -1}).Clean(); err == nil {
		t.Error("salário negativo passou")
	}
}

func TestResearchLinks(t *testing.T) {
	links := ResearchLinks("DESENVOLVEDOR BACKEND GOLANG AWS PLENO (Decision)", "Stone - Linkedin")
	joined := ""
	for _, l := range links {
		joined += l.URL + "\n"
	}
	for _, want := range []string{
		"glassdoor.com.br/Sal%C3%A1rios/desenvolvedor-backend-golang-aws-pleno-sal%C3%A1rio-SRCH_KO0,38.htm",
		"br.indeed.com/career/desenvolvedor-back-end/salaries",
		"br.indeed.com/cmp/Stone/salaries",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("faltou %s em\n%s", want, joined)
		}
	}
	if got := roleQuery("Desenvolvedor Python/Go Lang Pleno | Remoto"); got != "desenvolvedor python go pleno" {
		t.Errorf("roleQuery = %q", got)
	}
}
