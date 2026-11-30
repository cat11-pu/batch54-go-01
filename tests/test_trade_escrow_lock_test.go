package task

import (
	"errors"
	"sync"
	"testing"
	"time"

	impl "gsb/batch54-go-game-a-15"
)

var tradeBase = time.Date(2026, 7, 12, 10, 0, 0, 0, time.UTC)

func newHold() *impl.EscrowHold {
	return impl.NewEscrowHold(impl.HoldConfig{DefaultTTL: time.Hour})
}

func mustOpen(t *testing.T, h *impl.EscrowHold, tradeID, a, b string) {
	t.Helper()
	if err := h.Open(tradeID, a, b); err != nil {
		t.Fatalf("open %s: %v", tradeID, err)
	}
}

func item(id, name string) impl.ItemRef {
	return impl.ItemRef{ItemID: id, Name: name, Qty: 1}
}

func TestOpenRejectsDuplicateTrade(t *testing.T) {
	h := newHold()
	mustOpen(t, h, "t1", "alice", "bob")
	if err := h.Open("t1", "carol", "dave"); !errors.Is(err, impl.ErrTradeExists) {
		t.Fatalf("want ErrTradeExists, got %v", err)
	}
}

func TestOpenRejectsSamePlayer(t *testing.T) {
	h := newHold()
	if err := h.Open("t1", "alice", "alice"); !errors.Is(err, impl.ErrSamePlayer) {
		t.Fatalf("same player: want ErrSamePlayer, got %v", err)
	}
	if err := h.Open("t2", "", "bob"); !errors.Is(err, impl.ErrSamePlayer) {
		t.Fatalf("empty player: want ErrSamePlayer, got %v", err)
	}
}

func TestDepositRejectsUnknownTrade(t *testing.T) {
	h := newHold()
	if err := h.Deposit("t-missing", "alice", []impl.ItemRef{item("sword", "长剑")}); !errors.Is(err, impl.ErrUnknownTrade) {
		t.Fatalf("want ErrUnknownTrade, got %v", err)
	}
}

func TestDepositRejectsNonParty(t *testing.T) {
	h := newHold()
	mustOpen(t, h, "t1", "alice", "bob")
	if err := h.Deposit("t1", "carol", []impl.ItemRef{item("sword", "长剑")}); !errors.Is(err, impl.ErrNotParty) {
		t.Fatalf("want ErrNotParty, got %v", err)
	}
}

func TestDepositRejectsEmptyItems(t *testing.T) {
	h := newHold()
	mustOpen(t, h, "t1", "alice", "bob")
	if err := h.Deposit("t1", "alice", nil); !errors.Is(err, impl.ErrEmptyDeposit) {
		t.Fatalf("nil items: want ErrEmptyDeposit, got %v", err)
	}
	if err := h.Deposit("t1", "alice", []impl.ItemRef{{Name: "无名", Qty: 1}}); !errors.Is(err, impl.ErrEmptyDeposit) {
		t.Fatalf("empty item id: want ErrEmptyDeposit, got %v", err)
	}
}

func TestItemsReturnsDepositedCopies(t *testing.T) {
	h := newHold()
	mustOpen(t, h, "t1", "alice", "bob")
	if err := h.Deposit("t1", "alice", []impl.ItemRef{item("sword", "长剑")}); err != nil {
		t.Fatalf("deposit: %v", err)
	}
	got, err := h.Items("t1", "alice")
	if err != nil {
		t.Fatalf("items: %v", err)
	}
	if len(got) != 1 || got[0].ItemID != "sword" {
		t.Fatalf("unexpected items: %+v", got)
	}
	got[0].ItemID = "tampered"
	again, err := h.Items("t1", "alice")
	if err != nil {
		t.Fatalf("items again: %v", err)
	}
	if again[0].ItemID != "sword" {
		t.Fatalf("returned slice is not a copy: %+v", again)
	}
}

func TestConfirmRejectsUnknownTrade(t *testing.T) {
	h := newHold()
	if err := h.Confirm("t-missing", "alice"); !errors.Is(err, impl.ErrUnknownTrade) {
		t.Fatalf("want ErrUnknownTrade, got %v", err)
	}
}

func TestSwapRejectsBeforeBothConfirmed(t *testing.T) {
	h := newHold()
	mustOpen(t, h, "t1", "alice", "bob")
	if err := h.Deposit("t1", "alice", []impl.ItemRef{item("sword", "长剑")}); err != nil {
		t.Fatalf("deposit alice: %v", err)
	}
	if err := h.Deposit("t1", "bob", []impl.ItemRef{item("shield", "盾牌")}); err != nil {
		t.Fatalf("deposit bob: %v", err)
	}
	if err := h.Confirm("t1", "alice"); err != nil {
		t.Fatalf("confirm alice: %v", err)
	}
	if _, err := h.Swap("t1"); !errors.Is(err, impl.ErrNotConfirmed) {
		t.Fatalf("want ErrNotConfirmed, got %v", err)
	}
}

func TestSwapRejectsUnknownTrade(t *testing.T) {
	h := newHold()
	if _, err := h.Swap("t-missing"); !errors.Is(err, impl.ErrUnknownTrade) {
		t.Fatalf("want ErrUnknownTrade, got %v", err)
	}
}

func TestSwapMovesItemsBothWays(t *testing.T) {
	h := newHold()
	mustOpen(t, h, "t1", "alice", "bob")
	if err := h.Deposit("t1", "alice", []impl.ItemRef{item("sword", "长剑")}); err != nil {
		t.Fatalf("deposit alice: %v", err)
	}
	if err := h.Deposit("t1", "bob", []impl.ItemRef{item("shield", "盾牌")}); err != nil {
		t.Fatalf("deposit bob: %v", err)
	}
	if err := h.Confirm("t1", "alice"); err != nil {
		t.Fatalf("confirm alice: %v", err)
	}
	if err := h.Confirm("t1", "bob"); err != nil {
		t.Fatalf("confirm bob: %v", err)
	}

	result, err := h.Swap("t1")
	if err != nil {
		t.Fatalf("swap: %v", err)
	}
	if !result.Swapped || result.Total != 2 {
		t.Fatalf("unexpected swap result: %+v", result)
	}
	if len(result.ToA) != 1 || result.ToA[0].ItemID != "shield" {
		t.Fatalf("alice should receive shield: %+v", result.ToA)
	}
	if len(result.ToB) != 1 || result.ToB[0].ItemID != "sword" {
		t.Fatalf("bob should receive sword: %+v", result.ToB)
	}
	state, err := h.State("t1")
	if err != nil {
		t.Fatalf("state: %v", err)
	}
	if state.Status != impl.StatusSwapped {
		t.Fatalf("want status swapped, got %q", state.Status)
	}
}

func TestSwapTwiceRejects(t *testing.T) {
	h := newHold()
	mustOpen(t, h, "t1", "alice", "bob")
	if err := h.Deposit("t1", "alice", []impl.ItemRef{item("sword", "长剑")}); err != nil {
		t.Fatalf("deposit alice: %v", err)
	}
	if err := h.Confirm("t1", "alice"); err != nil {
		t.Fatalf("confirm alice: %v", err)
	}
	if err := h.Confirm("t1", "bob"); err != nil {
		t.Fatalf("confirm bob: %v", err)
	}
	if _, err := h.Swap("t1"); err != nil {
		t.Fatalf("first swap: %v", err)
	}
	if _, err := h.Swap("t1"); !errors.Is(err, impl.ErrAlreadySwapped) {
		t.Fatalf("want ErrAlreadySwapped, got %v", err)
	}
}

func TestCancelBlocksSwap(t *testing.T) {
	h := newHold()
	mustOpen(t, h, "t1", "alice", "bob")
	if err := h.Deposit("t1", "alice", []impl.ItemRef{item("sword", "长剑")}); err != nil {
		t.Fatalf("deposit: %v", err)
	}
	if err := h.Confirm("t1", "alice"); err != nil {
		t.Fatalf("confirm: %v", err)
	}
	if err := h.Cancel("t1", "买家下线"); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	if _, err := h.Swap("t1"); !errors.Is(err, impl.ErrTradeClosed) {
		t.Fatalf("want ErrTradeClosed, got %v", err)
	}
	if got := h.OpenTrades(); len(got) != 0 {
		t.Fatalf("cancelled trade still listed: %v", got)
	}
}

func TestCancelRejectsUnknownTrade(t *testing.T) {
	h := newHold()
	if err := h.Cancel("t-missing", "不存在"); !errors.Is(err, impl.ErrUnknownTrade) {
		t.Fatalf("want ErrUnknownTrade, got %v", err)
	}
}

func TestExpireReturnsOverdueTrades(t *testing.T) {
	h := newHold()
	mustOpen(t, h, "t1", "alice", "bob")
	mustOpen(t, h, "t2", "carol", "dave")
	if err := h.SetDeadline("t1", tradeBase.Add(time.Hour)); err != nil {
		t.Fatalf("deadline t1: %v", err)
	}
	if err := h.SetDeadline("t2", tradeBase.Add(48*time.Hour)); err != nil {
		t.Fatalf("deadline t2: %v", err)
	}

	expired := h.Expire(tradeBase.Add(2 * time.Hour))
	if len(expired) != 1 || expired[0] != "t1" {
		t.Fatalf("want [t1] expired, got %v", expired)
	}
	state, err := h.State("t1")
	if err != nil {
		t.Fatalf("state t1: %v", err)
	}
	if state.Status != impl.StatusExpired {
		t.Fatalf("want status expired, got %q", state.Status)
	}
	other, err := h.State("t2")
	if err != nil {
		t.Fatalf("state t2: %v", err)
	}
	if other.Status != impl.StatusOpen {
		t.Fatalf("t2 must stay open, got %q", other.Status)
	}
}

func TestConcurrentDepositsRemainConsistent(t *testing.T) {
	h := newHold()
	mustOpen(t, h, "t1", "alice", "bob")

	const perSide = 8
	var wg sync.WaitGroup
	errs := make(chan error, perSide*2)
	for i := 0; i < perSide; i++ {
		wg.Add(2)
		go func(i int) {
			defer wg.Done()
			if err := h.Deposit("t1", "alice", []impl.ItemRef{item("a-"+string(rune('a'+i)), "物品")}); err != nil {
				errs <- err
			}
		}(i)
		go func(i int) {
			defer wg.Done()
			if err := h.Deposit("t1", "bob", []impl.ItemRef{item("b-"+string(rune('a'+i)), "物品")}); err != nil {
				errs <- err
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent deposit: %v", err)
	}

	aItems, err := h.Items("t1", "alice")
	if err != nil {
		t.Fatalf("items alice: %v", err)
	}
	bItems, err := h.Items("t1", "bob")
	if err != nil {
		t.Fatalf("items bob: %v", err)
	}
	if len(aItems) != perSide || len(bItems) != perSide {
		t.Fatalf("want %d items per side, got %d and %d", perSide, len(aItems), len(bItems))
	}
	state, err := h.State("t1")
	if err != nil {
		t.Fatalf("state: %v", err)
	}
	if state.ItemCount != perSide*2 {
		t.Fatalf("want %d escrowed items, got %d", perSide*2, state.ItemCount)
	}
}
