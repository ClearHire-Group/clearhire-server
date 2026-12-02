//go:build integration

package auth

import (
	"context"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"

	"github.com/ClearHire-Group/clearhire-server/internal/database"
	"github.com/ClearHire-Group/clearhire-server/internal/domain/user"
)

// Os testes só aceitam o banco descartável da auditoria. Nunca usam DATABASE_URL
// nem o .env de desenvolvimento/produção e não apagam registros existentes.
func auditAuthService(t *testing.T) (*pgxpool.Pool, *service, string, string) {
	t.Helper()
	url := os.Getenv("AUDIT_DATABASE_URL")
	if url == "" {
		t.Skip("defina AUDIT_DATABASE_URL para um clearhire_audit local com migrations aplicadas")
	}
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal("AUDIT_DATABASE_URL inválida")
	}
	if cfg.ConnConfig.Database != "clearhire_audit" ||
		(cfg.ConnConfig.Host != "localhost" && cfg.ConnConfig.Host != "127.0.0.1" && cfg.ConnConfig.Host != "clearhire-pre-audit-db") {
		t.Fatal("os testes exigem clearhire_audit em localhost ou clearhire-pre-audit-db")
	}
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal("não foi possível abrir o banco de auditoria")
	}
	t.Cleanup(pool.Close)
	ctx := context.Background()
	var companyID, userID string
	if err := pool.QueryRow(ctx, "insert into companies(name) values ('Audit synthetic company') returning id").Scan(&companyID); err != nil {
		t.Fatal(err)
	}
	email := uuid.NewString() + "@example.test"
	hash, err := bcrypt.GenerateFromPassword([]byte("AuditPassword123!"), bcrypt.DefaultCost)
	if err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `insert into users(company_id,name,email,password_hash,role)
		values ($1,'Audit User',$2,$3,'owner') returning id`, companyID, email, string(hash)).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	svc := &service{repo: NewRepository(pool), users: user.NewRepository(pool), jwtSecret: "audit-only-signing-secret-at-least-32-characters",
		withTx: func(ctx context.Context, fn func(database.DB) error) error { return database.WithTx(ctx, pool, fn) }}
	return pool, svc, userID, email
}

func simultaneously(actions ...func() error) []error {
	start := make(chan struct{})
	errs := make([]error, len(actions))
	var wg sync.WaitGroup
	for i, action := range actions {
		wg.Add(1)
		go func(i int, action func() error) {
			defer wg.Done()
			<-start
			errs[i] = action()
		}(i, action)
	}
	close(start)
	wg.Wait()
	return errs
}

func TestConcurrentRefreshIsSingleUseAndRevokesSuccessorOnReplay(t *testing.T) {
	pool, svc, userID, email := auditAuthService(t)
	ctx := context.Background()
	pair, err := svc.Login(ctx, LoginRequest{Email: email, Password: "AuditPassword123!"})
	if err != nil {
		t.Fatal(err)
	}
	action := func() error { _, err := svc.Refresh(ctx, pair.RefreshToken); return err }
	errs := simultaneously(action, action)
	successes := 0
	for _, err := range errs {
		if err == nil {
			successes++
		}
	}
	if successes != 1 {
		t.Fatalf("refreshes bem-sucedidos = %d; esperado 1", successes)
	}
	var active int
	if err := pool.QueryRow(ctx, "select count(*) from refresh_tokens where user_id=$1 and revoked_at is null", userID).Scan(&active); err != nil {
		t.Fatal(err)
	}
	if active != 0 {
		t.Fatalf("reuso deixou %d refreshes ativos", active)
	}
}

type failingAuthDB struct {
	database.DB
	match string
}

func (db failingAuthDB) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	if strings.Contains(sql, db.match) {
		return pgconn.CommandTag{}, errors.New("synthetic write failure")
	}
	return db.DB.Exec(ctx, sql, args...)
}

func failAuthWrite(svc *service, pool *pgxpool.Pool, match string) {
	svc.withTx = func(ctx context.Context, fn func(database.DB) error) error {
		return database.WithTx(ctx, pool, func(db database.DB) error { return fn(failingAuthDB{DB: db, match: match}) })
	}
}

func TestRefreshFailureRollsBackSuccessorAndPreservesPreviousToken(t *testing.T) {
	pool, svc, userID, email := auditAuthService(t)
	ctx := context.Background()
	pair, err := svc.Login(ctx, LoginRequest{Email: email, Password: "AuditPassword123!"})
	if err != nil {
		t.Fatal(err)
	}
	failAuthWrite(svc, pool, "update refresh_tokens set revoked_at")
	if _, err := svc.Refresh(ctx, pair.RefreshToken); err == nil {
		t.Fatal("esperava falha de escrita")
	}
	var total, active int
	if err := pool.QueryRow(ctx, "select count(*),count(*) filter(where revoked_at is null) from refresh_tokens where user_id=$1", userID).Scan(&total, &active); err != nil {
		t.Fatal(err)
	}
	if total != 1 || active != 1 {
		t.Fatalf("rollback não preservou sessão original: total=%d ativos=%d", total, active)
	}
}

func storeAuditReset(t *testing.T, svc *service, userID string) string {
	t.Helper()
	raw := uuid.NewString()
	if err := svc.repo.CreatePasswordResetToken(context.Background(), userID, hashToken(raw), time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestConcurrentPasswordResetConsumesLinkOnce(t *testing.T) {
	_, svc, userID, _ := auditAuthService(t)
	raw := storeAuditReset(t, svc, userID)
	action := func() error { return svc.ConfirmPasswordReset(context.Background(), raw, "NewAuditPassword123!") }
	errs := simultaneously(action, action)
	successes := 0
	for _, err := range errs {
		if err == nil {
			successes++
		}
	}
	if successes != 1 {
		t.Fatalf("resets bem-sucedidos = %d; esperado 1", successes)
	}
}

func TestPasswordResetRollsBackPasswordAndLinkWhenRevocationFails(t *testing.T) {
	pool, svc, userID, _ := auditAuthService(t)
	ctx := context.Background()
	raw := storeAuditReset(t, svc, userID)
	failAuthWrite(svc, pool, "update refresh_tokens set revoked_at")
	if err := svc.ConfirmPasswordReset(ctx, raw, "NewAuditPassword123!"); err == nil {
		t.Fatal("esperava falha de revogação")
	}
	var passwordHash string
	var usedAt *time.Time
	if err := pool.QueryRow(ctx, "select password_hash from users where id=$1", userID).Scan(&passwordHash); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, "select used_at from password_reset_tokens where token_hash=$1", hashToken(raw)).Scan(&usedAt); err != nil {
		t.Fatal(err)
	}
	if usedAt != nil || bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte("AuditPassword123!")) != nil {
		t.Fatal("falha deixou senha ou link parcialmente alterado")
	}
}
