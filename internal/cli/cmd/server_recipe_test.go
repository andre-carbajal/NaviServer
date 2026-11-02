package cmd

import (
	"testing"

	"naviserver/pkg/sdk"
)

func TestAcceptedRecipeTermsRequiresEveryUniqueReviewedID(t *testing.T) {
	terms := []sdk.ConsentRequirement{
		{ID: "eula", Title: "Game EULA", Version: "1"},
		{ID: "provider", Title: "Provider terms", Version: "2"},
	}
	got, err := acceptedRecipeTerms(terms, []string{"provider", "eula"})
	if err != nil || len(got) != 2 || got[0].ID != "eula" || got[1].Version != "2" {
		t.Fatalf("valid acceptance was not normalized: %#v, %v", got, err)
	}
	for name, accepted := range map[string][]string{
		"missing":   {"eula"},
		"duplicate": {"eula", "eula"},
		"unknown":   {"eula", "other"},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := acceptedRecipeTerms(terms, accepted); err == nil {
				t.Fatal("invalid consent selection accepted")
			}
		})
	}
}
