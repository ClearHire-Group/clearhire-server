package campaign

import (
	"context"
	"testing"
)

type publicDescriptionRepo struct {
	Repository
	campaign *Campaign
	updated  bool
}

func (r *publicDescriptionRepo) FindByID(context.Context, string, string) (*Campaign, error) {
	return r.campaign, nil
}
func (r *publicDescriptionRepo) UpdateDetails(context.Context, string, string, UpdateDetailsInput) error {
	r.updated = true
	return nil
}
func (r *publicDescriptionRepo) PhaseCountsByCampaign(context.Context, string, string) ([]PhaseCount, error) {
	return nil, nil
}

func TestPublicDescriptionCannotBeClearedUntilLinkIsDisabled(t *testing.T) {
	for _, description := range []string{"", "  \t\n"} {
		repo := &publicDescriptionRepo{campaign: &Campaign{ID: "campaign", Description: "Original", AcceptsPublicApplications: true}}
		svc := &service{repo: repo}
		if _, err := svc.Update(context.Background(), "company", "campaign", UpdateCampaignRequest{Description: description}); err == nil {
			t.Fatal("descrição pública vazia aceita")
		}
		if repo.updated {
			t.Fatal("pedido inválido alterou a campanha")
		}
		repo.campaign.AcceptsPublicApplications = false
		if _, err := svc.Update(context.Background(), "company", "campaign", UpdateCampaignRequest{Description: description}); err != nil {
			t.Fatal(err)
		}
		if !repo.updated {
			t.Fatal("apagar descrição com link desligado deveria ser permitido")
		}
	}
}
