// Package apitoken gera e confere os tokens pessoais de API (jp_...) e diz o que um
// token só de leitura pode acessar.
//
// O token é "jp_" + 32 bytes aleatórios em base64url (43 caracteres). O banco guarda
// só o SHA-256 dele: com 256 bits de entropia não precisa de sal nem de hash lento, e
// a busca pelo hash é direta. Quem vê o banco não consegue usar o token.
package apitoken

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"path"
	"strings"
)

const (
	// Prefix marca um token pessoal de API (o JWT da sessão começa com "eyJ").
	Prefix = "jp_"
	// ScopeRead é o único escopo existente: só leitura das vagas.
	ScopeRead = "read"

	secretBytes = 32
	// displayLen é quanto do token aparece na lista (jp_ + 8), para reconhecer qual é qual.
	displayLen = len(Prefix) + 8
)

var encoding = base64.RawURLEncoding

// Generate devolve um token novo, o começo dele para exibir e o hash para guardar.
func Generate() (token, display string, hash []byte, err error) {
	b := make([]byte, secretBytes)
	if _, err = rand.Read(b); err != nil {
		return "", "", nil, err
	}
	token = Prefix + encoding.EncodeToString(b)
	return token, token[:displayLen], Hash(token), nil
}

// Hash é o que vai para o banco e o que a autenticação procura.
func Hash(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

// IsAPIToken diz se o texto tem cara de token pessoal (prefixo e tamanho certos, só
// caracteres base64url). Não consulta o banco.
func IsAPIToken(s string) bool {
	if !strings.HasPrefix(s, Prefix) {
		return false
	}
	body := s[len(Prefix):]
	if len(body) != encoding.EncodedLen(secretBytes) {
		return false
	}
	for _, c := range body {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
			return false
		}
	}
	return true
}

// readPrefixes são as áreas que um token só de leitura pode ler (caminhos sem o
// /api/v1). Cada uma vale para ela mesma e para o que estiver abaixo dela.
var readPrefixes = []string{
	"/jobs",             // pipeline: lista, vaga, currículos gerados
	"/discovery",        // catálogo do Descobrir
	"/applications",     // quadro de candidaturas
	"/auto-select/runs", // resultado das rodadas da Seleção com IA
}

// readExact são rotas liberadas só no caminho exato (nada abaixo delas).
var readExact = []string{
	"/users/me/career", // perfil de carreira: resumo, experiências, formação, habilidades, projetos
}

// ReadOnlyAllowed diz se um token só de leitura pode fazer esta requisição: só GET
// (ou HEAD) e só nas áreas acima. Caminho que não está na forma canônica (com "..",
// "//", "/." etc.) é recusado, para não escapar da lista.
func ReadOnlyAllowed(method, p string) bool {
	if method != "GET" && method != "HEAD" {
		return false
	}
	if p == "" || path.Clean(p) != p {
		return false
	}
	// /jobs/events é o SSE, que fica fora da API comum e só aceita a sessão do site.
	if p == "/jobs/events" {
		return false
	}
	for _, ex := range readExact {
		if p == ex {
			return true
		}
	}
	for _, pre := range readPrefixes {
		if p == pre || strings.HasPrefix(p, pre+"/") {
			return true
		}
	}
	return false
}
