package candidate

import (
	"context"
	"testing"
)

type blockedApplicationRepo struct {
	Repository
	extractionRead bool
}

func (r *blockedApplicationRepo) FindPublicCampaignRef(context.Context, string) (*PublicCampaignRef, error) {
	return &PublicCampaignRef{CompanyID: "company-a"}, nil
}

func (r *blockedApplicationRepo) PublicApplicationBlocked(context.Context, string, string) (bool, error) {
	return true, nil
}

func (r *blockedApplicationRepo) FindExistingApplication(context.Context, string, string) (bool, error) {
	r.extractionRead = true
	return false, nil
}

func TestPublicApplicationCannotReverseOptOutOrStartExtraction(t *testing.T) {
	repo := &blockedApplicationRepo{}
	svc := &service{repo: repo}
	err := svc.RegisterPublicApplication(context.Background(), "campaign", PublicApplicationInput{
		Consent: true, Name: "Synthetic Person", Email: "person@example.test", ResumeText: "synthetic resume",
	})
	if err == nil {
		t.Fatal("oposição foi ignorada")
	}
	if repo.extractionRead {
		t.Fatal("fluxo continuou após oposição, antes da extração")
	}
}
