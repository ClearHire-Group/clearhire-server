//go:build integration

package candidate

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPublicUpsertPreservesOptOutAndOriginalProfile(t *testing.T) {
	url := os.Getenv("AUDIT_DATABASE_URL")
	if url == "" {
		t.Skip("defina AUDIT_DATABASE_URL para o clearhire_audit local")
	}
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal("AUDIT_DATABASE_URL inválida")
	}
	if cfg.ConnConfig.Database != "clearhire_audit" ||
		(cfg.ConnConfig.Host != "localhost" && cfg.ConnConfig.Host != "127.0.0.1" && cfg.ConnConfig.Host != "clearhire-pre-audit-db") {
		t.Fatal("banco de auditoria local obrigatório")
	}
	ctx := context.Background()
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal("falha ao abrir banco de auditoria")
	}
	defer pool.Close()
	var companyID, talentID string
	if err := pool.QueryRow(ctx, "insert into companies(name) values ('Consent audit synthetic') returning id").Scan(&companyID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `insert into talents(company_id,name,email,origin,legal_basis,consent_state,summary)
		values($1,'Original Person','optout@example.test','cadastro_manual','consentimento','oposicao_exclusao','Original profile') returning id`, companyID).Scan(&talentID); err != nil {
		t.Fatal(err)
	}
	repo := NewRepository(pool)
	blocked, err := repo.PublicApplicationBlocked(ctx, companyID, "OPTOUT@example.test")
	if err != nil || !blocked {
		t.Fatal("oposição não detectada sem distinguir caixa")
	}
	_, err = repo.UpsertTalentFromPublicApplication(ctx, &TalentSeed{
		CompanyID: companyID, Name: "Replacement Person", Email: "optout@example.test", Summary: "Replacement profile",
		Origin: "candidatura_publica", LegalBasis: "consentimento", ConsentState: "consentido",
	})
	if err == nil {
		t.Fatal("UPSERT anônimo reverteu a oposição")
	}
	var name, state, summary string
	if err := pool.QueryRow(ctx, "select name,consent_state,summary from talents where id=$1", talentID).Scan(&name, &state, &summary); err != nil {
		t.Fatal(err)
	}
	if name != "Original Person" || state != "oposicao_exclusao" || summary != "Original profile" {
		t.Fatal("dados alterados apesar da oposição")
	}
}
