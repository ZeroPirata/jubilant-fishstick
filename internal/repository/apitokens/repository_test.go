package apitokens

// Teste de integração com Postgres de verdade: aplica todas as migrations e exercita
// as consultas. Só roda com JP_TEST_DATABASE_URL apontando para um banco DESCARTÁVEL
// (ele cria tabelas e usuários), por exemplo:
//
//	docker run -d --name jp-test-db -e POSTGRES_PASSWORD=x -p 127.0.0.1:55432:5432 postgres:17-alpine
//	JP_TEST_DATABASE_URL=postgres://postgres:x@127.0.0.1:55432/postgres?sslmode=disable go test ./internal/repository/apitokens/

import (
	"context"
	"database/sql"
	"errors"
	"hackton-treino/internal/apitoken"
	"os"
	"strings"
	"testing"
	"time"

	"hackton-treino/repository/migrations"

	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("JP_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("JP_TEST_DATABASE_URL não definido: teste de integração pulado")
	}
	sqlDB, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	goose.SetBaseFS(migrations.FS)
	goose.SetLogger(goose.NopLogger())
	if err := goose.SetDialect("postgres"); err != nil {
		t.Fatal(err)
	}
	if err := goose.Up(sqlDB, "."); err != nil {
		t.Fatalf("migrations: %v", err)
	}
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func newUser(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	var id string
	email := "apitoken-" + time.Now().Format("150405.000000000") + "@teste.local"
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO user_accounts (email, password_hash) VALUES ($1, 'x') RETURNING id::text`, email).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestIntegration_CicloDoToken(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	repo := New(pool)
	user := newUser(t, pool)
	other := newUser(t, pool)

	exp := time.Now().Add(24 * time.Hour)
	tok, plain, err := repo.Create(ctx, user, "Claude Duet", &exp)
	if err != nil {
		t.Fatal(err)
	}
	if !apitoken.IsAPIToken(plain) || !strings.HasPrefix(plain, tok.Prefix) || !tok.Active || tok.Scope != "read" {
		t.Fatalf("token criado inesperado: %+v", tok)
	}

	// O banco guarda só o hash: o texto do token não aparece em lugar nenhum.
	var stored int
	pool.QueryRow(ctx, `SELECT COUNT(*) FROM api_tokens WHERE token_hash = $1 AND position($2::bytea in token_hash) = 0`,
		apitoken.Hash(plain), []byte(plain)).Scan(&stored)
	if stored != 1 {
		t.Fatal("hash não encontrado no banco")
	}
	var leaked int
	pool.QueryRow(ctx, `SELECT COUNT(*) FROM api_tokens WHERE name = $1 OR token_prefix = $1`, plain).Scan(&leaked)
	if leaked != 0 {
		t.Fatal("token em texto puro no banco")
	}

	claims, err := repo.Authenticate(ctx, plain)
	if err != nil {
		t.Fatalf("autenticar: %v", err)
	}
	if claims.UserID != user || claims.Scope != "read" || !strings.HasPrefix(claims.JTI, "api-token:") {
		t.Fatalf("claims = %+v", claims)
	}

	list, _ := repo.List(ctx, user)
	if len(list) != 1 || list[0].LastUsedAt == nil {
		t.Fatalf("lista depois do uso = %+v (último uso deveria estar marcado)", list)
	}
	if l, _ := repo.List(ctx, other); len(l) != 0 {
		t.Fatal("outro usuário não pode ver o token")
	}
	if n, _ := repo.CountActive(ctx, user); n != 1 {
		t.Fatalf("ativos = %d", n)
	}

	// Outro usuário não revoga; o dono revoga uma vez só.
	if ok, _ := repo.Revoke(ctx, other, tok.ID); ok {
		t.Fatal("outro usuário revogou o token")
	}
	if ok, err := repo.Revoke(ctx, user, tok.ID); !ok || err != nil {
		t.Fatalf("revogar: %v %v", ok, err)
	}
	if ok, _ := repo.Revoke(ctx, user, tok.ID); ok {
		t.Fatal("revogar de novo deveria dar false")
	}
	if ok, err := repo.Revoke(ctx, user, "não-é-uuid"); ok || err != nil {
		t.Fatalf("id inválido: %v %v", ok, err)
	}
	if _, err := repo.Authenticate(ctx, plain); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("token revogado autenticou: %v", err)
	}
	if n, _ := repo.CountActive(ctx, user); n != 0 {
		t.Fatalf("ativos depois de revogar = %d", n)
	}
}

func TestIntegration_VencidoEUsuarioApagado(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	repo := New(pool)

	user := newUser(t, pool)
	past := time.Now().Add(-time.Minute)
	_, vencido, _ := repo.Create(ctx, user, "vencido", &past)
	if _, err := repo.Authenticate(ctx, vencido); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("token vencido autenticou: %v", err)
	}

	_, semValidade, _ := repo.Create(ctx, user, "sem validade", nil)
	if _, err := repo.Authenticate(ctx, semValidade); err != nil {
		t.Fatalf("token sem validade: %v", err)
	}
	list, _ := repo.List(ctx, user)
	if len(list) != 2 || !list[0].Active || list[1].Active {
		t.Fatalf("ativos deveriam vir primeiro: %+v", list)
	}

	pool.Exec(ctx, `UPDATE user_accounts SET deleted_at = now() WHERE id = $1`, user)
	if _, err := repo.Authenticate(ctx, semValidade); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("token de usuário apagado autenticou: %v", err)
	}

	falso, _, _, _ := apitoken.Generate()
	if _, err := repo.Authenticate(ctx, falso); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("token desconhecido: %v", err)
	}
	if _, err := repo.Authenticate(ctx, "jp_curto"); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("formato inválido: %v", err)
	}
}

func TestIntegration_MigrationDown(t *testing.T) {
	pool := testPool(t)
	dsn := os.Getenv("JP_TEST_DATABASE_URL")
	sqlDB, _ := sql.Open("pgx", dsn)
	defer sqlDB.Close()
	// Desce até antes da 00033 (api_tokens), e não "um passo": migrations mais novas
	// (00034, remuneração) também precisam voltar limpas.
	if err := goose.DownTo(sqlDB, ".", 32); err != nil {
		t.Fatalf("down: %v", err)
	}
	var exists bool
	pool.QueryRow(context.Background(), `SELECT to_regclass('api_tokens') IS NOT NULL`).Scan(&exists)
	if exists {
		t.Fatal("down não removeu api_tokens")
	}
	pool.QueryRow(context.Background(), `SELECT to_regclass('user_compensation') IS NOT NULL
		OR EXISTS (SELECT 1 FROM information_schema.columns WHERE table_name = 'jobs' AND column_name = 'pay_estimate')`).Scan(&exists)
	if exists {
		t.Fatal("down não removeu user_compensation / jobs.pay_estimate")
	}
	if err := goose.Up(sqlDB, "."); err != nil {
		t.Fatalf("up de novo: %v", err)
	}
}
