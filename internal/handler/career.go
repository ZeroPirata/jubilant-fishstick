package handler

import (
	"context"
	"hackton-treino/internal/db"
	"hackton-treino/internal/middleware"
	"hackton-treino/internal/repository"
	"net/http"

	"github.com/jackc/pgx/v5/pgtype"
	"go.uber.org/zap"
)

// CareerSource é o que o perfil de carreira lê do repositório de usuários.
type CareerSource interface {
	QuerySelectProfile(ctx context.Context, userID string) (db.QuerySelectProfileRow, *repository.RepositoryError)
	QuerySelectAllExperiences(ctx context.Context, userID string) ([]db.UserExperience, *repository.RepositoryError)
	QuerySelectAllAcademicHistories(ctx context.Context, userID string) ([]db.UserAcademicHistory, *repository.RepositoryError)
	QuerySelectAllSkills(ctx context.Context, userID string) ([]db.UserSkill, *repository.RepositoryError)
	QuerySelectAllProjects(ctx context.Context, userID string) ([]db.UserProject, *repository.RepositoryError)
}

// Perfil de carreira (GET /users/me/career): o que um token de API só de
// leitura pode ver do perfil. Cada campo é listado à mão: e-mail, telefone,
// e-mail de contato, links, ids de usuário e dados da conta nunca entram, nem
// se aparecerem nas tabelas depois.
type careerProfile struct {
	FullName    string             `json:"full_name"`
	About       string             `json:"about"`
	Experiences []careerExperience `json:"experiences"`
	Education   []careerEducation  `json:"education"`
	Skills      []careerSkill      `json:"skills"`
	Projects    []careerProject    `json:"projects"`
}

type careerExperience struct {
	Company      string   `json:"company"`
	Role         string   `json:"role"`
	Description  string   `json:"description"`
	Current      bool     `json:"current"`
	StartDate    string   `json:"start_date"`
	EndDate      string   `json:"end_date"`
	TechStack    []string `json:"tech_stack"`
	Achievements []string `json:"achievements"`
}

type careerEducation struct {
	Institution string `json:"institution"`
	Course      string `json:"course"`
	Description string `json:"description"`
	StartDate   string `json:"start_date"`
	EndDate     string `json:"end_date"`
}

type careerSkill struct {
	Name  string `json:"name"`
	Level string `json:"level"`
}

type careerProject struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	URL         string   `json:"url"`
	Tags        []string `json:"tags"`
	Academic    bool     `json:"academic"`
	StartDate   string   `json:"start_date"`
	EndDate     string   `json:"end_date"`
}

type CareerHandler struct {
	*BaseHandler
	Users CareerSource
}

func NewCareerHandler(logger *zap.Logger, users CareerSource) *CareerHandler {
	return &CareerHandler{BaseHandler: NewBaseHandler(logger), Users: users}
}

func (h *CareerHandler) Get(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.GetUserID(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, ErrUserNotAllowed.Error())
		return
	}
	uid := userID.String()
	ctx := r.Context()

	prof, errR := h.Users.QuerySelectProfile(ctx, uid)
	if errR != nil && errR.StatusCode != http.StatusNotFound {
		writeRepositoryError(w, errR)
		return
	}
	exps, errR := h.Users.QuerySelectAllExperiences(ctx, uid)
	if errR != nil {
		writeRepositoryError(w, errR)
		return
	}
	edu, errR := h.Users.QuerySelectAllAcademicHistories(ctx, uid)
	if errR != nil {
		writeRepositoryError(w, errR)
		return
	}
	skills, errR := h.Users.QuerySelectAllSkills(ctx, uid)
	if errR != nil {
		writeRepositoryError(w, errR)
		return
	}
	projects, errR := h.Users.QuerySelectAllProjects(ctx, uid)
	if errR != nil {
		writeRepositoryError(w, errR)
		return
	}

	out := careerProfile{
		FullName:    prof.FullName.String,
		About:       prof.About.String,
		Experiences: make([]careerExperience, 0, len(exps)),
		Education:   make([]careerEducation, 0, len(edu)),
		Skills:      make([]careerSkill, 0, len(skills)),
		Projects:    make([]careerProject, 0, len(projects)),
	}
	for _, e := range exps {
		out.Experiences = append(out.Experiences, careerExperience{
			Company: e.CompanyName, Role: e.JobRole, Description: e.Description.String,
			Current: e.IsCurrentJob, StartDate: dateStr(e.StartDate), EndDate: dateStr(e.EndDate),
			TechStack: nonNil(e.TechStack), Achievements: nonNil(e.Achievements),
		})
	}
	for _, a := range edu {
		out.Education = append(out.Education, careerEducation{
			Institution: a.InstitutionName, Course: a.CourseName, Description: a.Description.String,
			StartDate: dateStr(a.StartDate), EndDate: dateStr(a.EndDate),
		})
	}
	for _, s := range skills {
		out.Skills = append(out.Skills, careerSkill{Name: s.SkillName, Level: string(s.ProficiencyLevel)})
	}
	for _, p := range projects {
		out.Projects = append(out.Projects, careerProject{
			Name: p.ProjectName, Description: p.Description, URL: p.ProjectUrl.String,
			Tags: nonNil(p.Tags), Academic: p.IsAcademic,
			StartDate: dateStr(p.StartDate), EndDate: dateStr(p.EndDate),
		})
	}
	writeJSON(w, http.StatusOK, out)
}

func dateStr(d pgtype.Date) string {
	if !d.Valid {
		return ""
	}
	return d.Time.Format("2006-01-02")
}
