package task

import (
	"errors"
	"testing"
	"time"

	impl "gsb/batch54-go-game-a-03"
)

var forgeBase = time.Date(2026, 11, 30, 20, 0, 0, 0, time.UTC)

func newForge(now func() time.Time) *impl.ReforgePlan {
	return impl.NewReforgePlan(impl.ForgeConfig{DefaultTTL: 30 * time.Second, MaxAffixesPerItem: 4, Now: now})
}

func seedForge(t *testing.T, f *impl.ReforgePlan) {
	t.Helper()
	if err := f.RegisterAffix(impl.AffixSpec{AffixID: "fire_rune", Family: "fire", Tier: 2}); err != nil {
		t.Fatalf("register fire affix: %v", err)
	}
	if err := f.RegisterAffix(impl.AffixSpec{AffixID: "frost_rune", Family: "frost", Tier: 2}); err != nil {
		t.Fatalf("register frost affix: %v", err)
	}
	cost := []impl.MaterialRef{{MaterialID: "ember", Tier: 2, Count: 2}}
	if err := f.RegisterRecipe(impl.RecipeSpec{RecipeID: "recipe_fire", Family: "fire", TierGate: 2, MaxAffixes: 4, TTL: 30 * time.Second, Cost: cost}); err != nil {
		t.Fatalf("register recipe: %v", err)
	}
	if err := f.RegisterItem(forgeHost()); err != nil {
		t.Fatalf("register host item: %v", err)
	}
}

func forgeHost() impl.ItemRef {
	return impl.ItemRef{
		ItemID:   "host1",
		PlayerID: "p1",
		Version:  1,
		Affixes:  []impl.Affix{{AffixID: "frost_rune", Family: "frost", Tier: 2, Value: 10}},
	}
}

func forgeDonor() impl.ItemRef {
	return impl.ItemRef{
		ItemID:   "donor1",
		PlayerID: "p1",
		Version:  1,
		Affixes:  []impl.Affix{{AffixID: "fire_rune", Family: "fire", Tier: 2, Value: 15}},
	}
}

func forgeMats() []impl.MaterialRef {
	return []impl.MaterialRef{{MaterialID: "ember", Tier: 2, Count: 2}}
}

func TestPreviewFillsPlanIDAndExpiry(t *testing.T) {
	f := newForge(func() time.Time { return forgeBase })
	seedForge(t, f)
	plan, err := f.Preview("recipe_fire", forgeDonor(), forgeHost())
	if err != nil {
		t.Fatalf("preview: %v", err)
	}
	if plan.PlanID == "" {
		t.Fatal("want non-empty plan id")
	}
	if !plan.ExpiresAt.Equal(forgeBase.Add(30 * time.Second)) {
		t.Fatalf("want expiry %v, got %v", forgeBase.Add(30*time.Second), plan.ExpiresAt)
	}
	if len(plan.Cost) != 1 || plan.Cost[0].MaterialID != "ember" || plan.Cost[0].Count != 2 {
		t.Fatalf("unexpected cost: %+v", plan.Cost)
	}
	if len(plan.Result) != 2 {
		t.Fatalf("want 2 result affixes, got %d", len(plan.Result))
	}
}

func TestPreviewUnknownRecipe(t *testing.T) {
	f := newForge(func() time.Time { return forgeBase })
	seedForge(t, f)
	if _, err := f.Preview("missing", forgeDonor(), forgeHost()); !errors.Is(err, impl.ErrUnknownRecipe) {
		t.Fatalf("want ErrUnknownRecipe, got %v", err)
	}
}

func TestPreviewRejectsSameItem(t *testing.T) {
	f := newForge(func() time.Time { return forgeBase })
	seedForge(t, f)
	donor := forgeDonor()
	donor.ItemID = "host1"
	if _, err := f.Preview("recipe_fire", donor, forgeHost()); !errors.Is(err, impl.ErrSameItem) {
		t.Fatalf("want ErrSameItem, got %v", err)
	}
}

func TestPreviewRejectsUnknownAffix(t *testing.T) {
	f := newForge(func() time.Time { return forgeBase })
	seedForge(t, f)
	donor := forgeDonor()
	donor.Affixes = []impl.Affix{{AffixID: "void_rune", Family: "void", Tier: 1, Value: 8}}
	if _, err := f.Preview("recipe_fire", donor, forgeHost()); !errors.Is(err, impl.ErrUnknownAffix) {
		t.Fatalf("want ErrUnknownAffix, got %v", err)
	}
}

func TestPreviewRejectsFamilyMismatch(t *testing.T) {
	f := newForge(func() time.Time { return forgeBase })
	seedForge(t, f)
	donor := forgeDonor()
	donor.Affixes = []impl.Affix{{AffixID: "frost_rune", Family: "frost", Tier: 2, Value: 9}}
	if _, err := f.Preview("recipe_fire", donor, forgeHost()); !errors.Is(err, impl.ErrFamilyMismatch) {
		t.Fatalf("want ErrFamilyMismatch, got %v", err)
	}
}

func TestCommitUnknownPlan(t *testing.T) {
	f := newForge(func() time.Time { return forgeBase })
	seedForge(t, f)
	if _, err := f.Commit("plan-missing", forgeMats()); !errors.Is(err, impl.ErrUnknownPlan) {
		t.Fatalf("want ErrUnknownPlan, got %v", err)
	}
}

func TestCommitExpiredPlan(t *testing.T) {
	now := forgeBase
	f := newForge(func() time.Time { return now })
	seedForge(t, f)
	plan, err := f.Preview("recipe_fire", forgeDonor(), forgeHost())
	if err != nil {
		t.Fatalf("preview: %v", err)
	}
	now = forgeBase.Add(31 * time.Second)
	if _, err := f.Commit(plan.PlanID, forgeMats()); !errors.Is(err, impl.ErrPlanExpired) {
		t.Fatalf("want ErrPlanExpired, got %v", err)
	}
}

func TestCommitSuccessConsumesAndRecords(t *testing.T) {
	f := newForge(func() time.Time { return forgeBase })
	seedForge(t, f)
	plan, err := f.Preview("recipe_fire", forgeDonor(), forgeHost())
	if err != nil {
		t.Fatalf("preview: %v", err)
	}
	res, err := f.Commit(plan.PlanID, forgeMats())
	if err != nil {
		t.Fatalf("commit: %v", err)
	}
	if res.PlanID != plan.PlanID || res.HostItemID != "host1" {
		t.Fatalf("unexpected result header: %+v", res)
	}
	if len(res.Applied) != 1 || res.Applied[0].AffixID != "fire_rune" {
		t.Fatalf("unexpected applied affixes: %+v", res.Applied)
	}
	if len(res.Consumed) != 1 || res.Consumed[0].Count != 2 {
		t.Fatalf("unexpected consumed materials: %+v", res.Consumed)
	}
	records, err := f.Ledger("p1", 10)
	if err != nil {
		t.Fatalf("ledger: %v", err)
	}
	if len(records) != 1 || records[0].PlanID != plan.PlanID || records[0].DonorItemID != "donor1" {
		t.Fatalf("unexpected ledger: %+v", records)
	}
}

func TestCommitRejectsReuse(t *testing.T) {
	f := newForge(func() time.Time { return forgeBase })
	seedForge(t, f)
	plan, err := f.Preview("recipe_fire", forgeDonor(), forgeHost())
	if err != nil {
		t.Fatalf("preview: %v", err)
	}
	if _, err := f.Commit(plan.PlanID, forgeMats()); err != nil {
		t.Fatalf("first commit: %v", err)
	}
	if _, err := f.Commit(plan.PlanID, forgeMats()); !errors.Is(err, impl.ErrPlanUsed) {
		t.Fatalf("want ErrPlanUsed, got %v", err)
	}
}

func TestCancelThenCommitFails(t *testing.T) {
	f := newForge(func() time.Time { return forgeBase })
	seedForge(t, f)
	plan, err := f.Preview("recipe_fire", forgeDonor(), forgeHost())
	if err != nil {
		t.Fatalf("preview: %v", err)
	}
	if err := f.Cancel(plan.PlanID); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	if _, err := f.Commit(plan.PlanID, forgeMats()); !errors.Is(err, impl.ErrUnknownPlan) {
		t.Fatalf("commit after cancel: want ErrUnknownPlan, got %v", err)
	}
	if err := f.Cancel(plan.PlanID); !errors.Is(err, impl.ErrUnknownPlan) {
		t.Fatalf("second cancel: want ErrUnknownPlan, got %v", err)
	}
}

func TestLedgerNewestFirstWithLimit(t *testing.T) {
	f := newForge(func() time.Time { return forgeBase })
	seedForge(t, f)
	var planIDs []string
	for i := 0; i < 3; i++ {
		plan, err := f.Preview("recipe_fire", forgeDonor(), forgeHost())
		if err != nil {
			t.Fatalf("preview %d: %v", i, err)
		}
		if _, err := f.Commit(plan.PlanID, forgeMats()); err != nil {
			t.Fatalf("commit %d: %v", i, err)
		}
		planIDs = append(planIDs, plan.PlanID)
	}
	records, err := f.Ledger("p1", 2)
	if err != nil {
		t.Fatalf("ledger: %v", err)
	}
	if len(records) != 2 {
		t.Fatalf("want 2 records, got %d", len(records))
	}
	if records[0].PlanID != planIDs[2] || records[1].PlanID != planIDs[1] {
		t.Fatalf("want newest first %q,%q, got %q,%q", planIDs[2], planIDs[1], records[0].PlanID, records[1].PlanID)
	}
}

func TestValidateRejectsOverAffixLimit(t *testing.T) {
	f := newForge(func() time.Time { return forgeBase })
	hostAffixes := []impl.Affix{
		{AffixID: "a", Family: "a", Tier: 1, Value: 1},
		{AffixID: "b", Family: "b", Tier: 1, Value: 1},
		{AffixID: "c", Family: "c", Tier: 1, Value: 1},
		{AffixID: "d", Family: "d", Tier: 1, Value: 1},
	}
	plan := impl.ReforgePlan{
		PlanID:    "plan-check",
		RecipeID:  "recipe_fire",
		PlayerID:  "p1",
		Host:      impl.ItemRef{ItemID: "host1", PlayerID: "p1", Version: 1, Affixes: hostAffixes},
		Result:    append(append([]impl.Affix{}, hostAffixes...), impl.Affix{AffixID: "e", Family: "e", Tier: 1, Value: 1}),
		Cost:      forgeMats(),
		ExpiresAt: forgeBase.Add(30 * time.Second),
	}
	if err := f.Validate(plan); !errors.Is(err, impl.ErrAffixLimit) {
		t.Fatalf("want ErrAffixLimit, got %v", err)
	}
}

func TestTierOfRegisteredAffix(t *testing.T) {
	f := newForge(func() time.Time { return forgeBase })
	if err := f.RegisterAffix(impl.AffixSpec{AffixID: "thunder_rune", Family: "thunder", Tier: 3}); err != nil {
		t.Fatalf("register affix: %v", err)
	}
	if got := f.TierOf("thunder_rune"); got != 3 {
		t.Fatalf("want tier 3, got %d", got)
	}
}

func TestRegisterRecipeDuplicate(t *testing.T) {
	f := newForge(func() time.Time { return forgeBase })
	seedForge(t, f)
	cost := []impl.MaterialRef{{MaterialID: "ember", Tier: 2, Count: 2}}
	recipe := impl.RecipeSpec{RecipeID: "recipe_fire", Family: "fire", TierGate: 2, MaxAffixes: 4, TTL: 30 * time.Second, Cost: cost}
	if err := f.RegisterRecipe(recipe); !errors.Is(err, impl.ErrRecipeExists) {
		t.Fatalf("want ErrRecipeExists, got %v", err)
	}
}

func TestCommitRejectsMaterialCountMismatch(t *testing.T) {
	f := newForge(func() time.Time { return forgeBase })
	seedForge(t, f)
	plan, err := f.Preview("recipe_fire", forgeDonor(), forgeHost())
	if err != nil {
		t.Fatalf("preview: %v", err)
	}
	short := []impl.MaterialRef{{MaterialID: "ember", Tier: 2, Count: 1}}
	if _, err := f.Commit(plan.PlanID, short); !errors.Is(err, impl.ErrMaterialShort) {
		t.Fatalf("want ErrMaterialShort, got %v", err)
	}
}
