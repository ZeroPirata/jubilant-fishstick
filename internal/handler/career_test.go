package handler

import (
	"context"
	"encoding/json"
	"hackton-treino/internal/db"
	"hackton-treino/internal/middleware"
	"hackton-treino/internal/repository"
	"hackton-treino/internal/security"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"go.uber.org/zap"
)

const (
	segEmail    = "pessoa.secreta@exemplo.com"
	segContato  = "contato.secreto@exemplo.com"
	segTelefone = "+55 11 98888-7777"
	segLinkedin = "https://linkedin.com/in/perfil-secreto"
	segGithub   = "https://github.com/perfil-secreto"
	segPortfol  = "https://site-secreto.dev"
	segOutros   = "outro-link-secreto"
	userUUID    = "550e8400-e29b-41d4-a716-446655440000"
)

type careerStub struct{ profErr *repository.RepositoryError }

func txt(s string) pgtype.Text { return pgtype.Text{String: s, Valid: true} }
func day(s string) pgtype.Date {
	t, _ := time.Parse("2006-01-02", s)
	return pgtype.Date{Time: t, Valid: true}
}
func uuidOf(s string) pgtype.UUID { var u pgtype.UUID; _ = u.Scan(s); return u }

func (careerStub) QuerySelectAllExperiences(context.Context, string) ([]db.UserExperience, *repository.RepositoryError) {
	return []db.UserExperience{{ID: uuidOf(userUUID), UserID: uuidOf(userUUID), CompanyName: "Empresa X", JobRole: "Dev Back-end",
		Description: txt("APIs em Go"), IsCurrentJob: true, StartDate: day("2024-01-01"), TechStack: []string{"Go"}, Tags: []string{"tag-interna"}}}, nil
}
func (careerStub) QuerySelectAllAcademicHistories(context.Context, string) ([]db.UserAcademicHistory, *repository.RepositoryError) {
	return []db.UserAcademicHistory{{UserID: uuidOf(userUUID), InstitutionName: "Fatec", CourseName: "ADS", StartDate: day("2019-02-01"), EndDate: day("2021-12-01")}}, nil
}
func (careerStub) QuerySelectAllSkills(context.Context, string) ([]db.UserSkill, *repository.RepositoryError) {
	return []db.UserSkill{{UserID: uuidOf(userUUID), SkillName: "Go", ProficiencyLevel: db.SkillLevelAdvanced}}, nil
}
func (careerStub) QuerySelectAllProjects(context.Context, string) ([]db.UserProject, *repository.RepositoryError) {
	return []db.UserProject{{UserID: uuidOf(userUUID), ProjectName: "JobPipeline", Description: "Currículos", ProjectUrl: txt("https://jobpipeline.exemplo"), Tags: []string{"go"}}}, nil
}
func (s careerStub) QuerySelectProfile(context.Context, string) (db.QuerySelectProfileRow, *repository.RepositoryError) {
	if s.profErr != nil {
		return db.QuerySelectProfileRow{}, s.profErr
	}
	return db.QuerySelectProfileRow{
		Email: segEmail, FullName: txt("Pessoa Teste"), Phone: txt(segTelefone), About: txt("Dev back-end"),
		ContactEmail: txt(segContato), LinkedinUrl: txt(segLinkedin), GithubUrl: txt(segGithub),
		PortfolioUrl: txt(segPortfol), OtherLinks: []byte(`[{"url":"` + segOutros + `"}]`),
	}, nil
}

func careerGet(t *testing.T, s careerStub, scope string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/users/me/career", nil)
	req = req.WithContext(context.WithValue(req.Context(), middleware.ContextKeyUserID,
		security.ValidatedClaims{UserID: userUUID, Scope: scope}))
	rec := httptest.NewRecorder()
	NewCareerHandler(zap.NewNop(), s).Get(rec, req)
	return rec
}

func TestCareer_SemDadosSensiveis(t *testing.T) {
	rec := careerGet(t, careerStub{}, "read")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d (%s)", rec.Code, rec.Body)
	}
	body := rec.Body.String()
	for _, segredo := range []string{segEmail, segContato, segTelefone, segLinkedin, segGithub, segPortfol, segOutros, userUUID, "tag-interna"} {
		if strings.Contains(body, segredo) {
			t.Errorf("perfil de carreira expõe %q:\n%s", segredo, body)
		}
	}
	lower := strings.ToLower(body)
	for _, campo := range []string{"email", "phone", "telefone", "contact", "linkedin", "github_url", "portfolio", "other_links", "password", "user_id", "address", "endereco", "token", "is_admin", "is_master"} {
		if strings.Contains(lower, `"`+campo) {
			t.Errorf("campo sensível %q no JSON:\n%s", campo, body)
		}
	}
}

func TestCareer_ConteudoDeCarreira(t *testing.T) {
	rec := careerGet(t, careerStub{}, "read")
	var out struct{ Data careerProfile }
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	d := out.Data
	if d.FullName != "Pessoa Teste" || d.About != "Dev back-end" {
		t.Errorf("nome/resumo = %q / %q", d.FullName, d.About)
	}
	if len(d.Experiences) != 1 || d.Experiences[0].Role != "Dev Back-end" || !d.Experiences[0].Current || d.Experiences[0].StartDate != "2024-01-01" || d.Experiences[0].EndDate != "" {
		t.Errorf("experiências = %+v", d.Experiences)
	}
	if len(d.Education) != 1 || d.Education[0].Course != "ADS" {
		t.Errorf("formação = %+v", d.Education)
	}
	if len(d.Skills) != 1 || d.Skills[0].Level != "advanced" {
		t.Errorf("habilidades = %+v", d.Skills)
	}
	if len(d.Projects) != 1 || d.Projects[0].URL != "https://jobpipeline.exemplo" {
		t.Errorf("projetos = %+v", d.Projects)
	}
}

func TestCareer_PerfilAindaNaoPreenchido(t *testing.T) {
	rec := careerGet(t, careerStub{profErr: &repository.RepositoryError{StatusCode: http.StatusNotFound, Message: "not found"}}, "read")
	if rec.Code != http.StatusOK {
		t.Fatalf("sem user_profiles ainda deveria dar 200 com o resto, veio %d", rec.Code)
	}
}

func TestCareer_SemUsuario(t *testing.T) {
	rec := httptest.NewRecorder()
	NewCareerHandler(zap.NewNop(), careerStub{}).Get(rec, httptest.NewRequest(http.MethodGet, "/users/me/career", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("sem sessão = %d, quer 401", rec.Code)
	}
}
