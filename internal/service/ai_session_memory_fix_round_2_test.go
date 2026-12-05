package service

import (
	"context"
	"errors"
	"testing"

	"ITAssetPro/internal/model"
)

func pendingProposalBase(value string) *string { return &value }

func loadRound2Pending(t *testing.T, manager *AISessionMemoryManager, actor ActorContext) SessionContext {
	t.Helper()
	loaded, err := manager.Load(context.Background(), actor, "test", "", 100)
	if err != nil {
		t.Fatalf("reload memory: %v", err)
	}
	return loaded
}

func TestAISessionMemoryFixRound2PendingProposalMerge(t *testing.T) {
	t.Run("normal/same_version_set_from_empty_succeeds", func(t *testing.T) {
		db := openAISessionMemoryTestDB(t)
		createMemorySession(t, db, 801, 701)
		seedSessionMemory(t, db, 701, 801, 1, "base", SelectedEntities{}, "")
		manager := NewAISessionMemoryManager(db, &fixedMemoryTokenEstimator{tokens: 1}, nil)
		actor := memoryActor(701, 801)

		version, err := manager.SaveWithRetry(context.Background(), actor, 1, MemoryUpdate{
			BasePendingProposalID: pendingProposalBase(""),
			PendingProposalID:     "proposal-new",
		})
		if err != nil {
			t.Fatalf("set pending proposal: %v", err)
		}
		if loaded := loadRound2Pending(t, manager, actor); version != 2 || loaded.PendingProposalID != "proposal-new" {
			t.Fatalf("version=%d pending=%q, want version 2 proposal-new", version, loaded.PendingProposalID)
		}
	})

	t.Run("normal/conflict_with_unchanged_pending_allows_caller_update", func(t *testing.T) {
		db := openAISessionMemoryTestDB(t)
		createMemorySession(t, db, 802, 702)
		seedSessionMemory(t, db, 702, 802, 1, "base", SelectedEntities{}, "proposal-base")
		manager := NewAISessionMemoryManager(db, &fixedMemoryTokenEstimator{tokens: 1}, nil)
		actor := memoryActor(702, 802)
		if _, err := manager.Save(context.Background(), actor, 1, MemoryUpdate{Summary: "unrelated-newer-summary"}); err != nil {
			t.Fatalf("write unrelated newer version: %v", err)
		}

		version, err := manager.SaveWithRetry(context.Background(), actor, 1, MemoryUpdate{
			BasePendingProposalID: pendingProposalBase("proposal-base"),
			PendingProposalID:     "proposal-replacement",
		})
		if err != nil {
			t.Fatalf("retry update with unchanged pending: %v", err)
		}
		if loaded := loadRound2Pending(t, manager, actor); version != 3 || loaded.PendingProposalID != "proposal-replacement" {
			t.Fatalf("version=%d pending=%q, want legal replacement", version, loaded.PendingProposalID)
		}
	})

	t.Run("boundary/stale_set_does_not_resurrect_newer_clear", func(t *testing.T) {
		db := openAISessionMemoryTestDB(t)
		createMemorySession(t, db, 803, 703)
		seedSessionMemory(t, db, 703, 803, 1, "base", SelectedEntities{}, "proposal-cleared-later")
		manager := NewAISessionMemoryManager(db, &fixedMemoryTokenEstimator{tokens: 1}, nil)
		actor := memoryActor(703, 803)
		if _, err := manager.Save(context.Background(), actor, 1, MemoryUpdate{ClearPendingProposal: true}); err != nil {
			t.Fatalf("clear pending proposal in newer version: %v", err)
		}

		version, err := manager.SaveWithRetry(context.Background(), actor, 1, MemoryUpdate{
			BasePendingProposalID: pendingProposalBase("proposal-cleared-later"),
			PendingProposalID:     "stale-resurrection",
		})
		if err != nil {
			t.Fatalf("retry stale set: %v", err)
		}
		if loaded := loadRound2Pending(t, manager, actor); version != 3 || loaded.PendingProposalID != "" {
			t.Fatalf("version=%d pending=%q, want newer clear preserved", version, loaded.PendingProposalID)
		}
	})

	t.Run("boundary/stale_set_does_not_replace_newer_set", func(t *testing.T) {
		db := openAISessionMemoryTestDB(t)
		createMemorySession(t, db, 804, 704)
		seedSessionMemory(t, db, 704, 804, 1, "base", SelectedEntities{}, "proposal-base")
		manager := NewAISessionMemoryManager(db, &fixedMemoryTokenEstimator{tokens: 1}, nil)
		actor := memoryActor(704, 804)
		if _, err := manager.Save(context.Background(), actor, 1, MemoryUpdate{PendingProposalID: "proposal-newer"}); err != nil {
			t.Fatalf("set newer pending proposal: %v", err)
		}

		_, err := manager.SaveWithRetry(context.Background(), actor, 1, MemoryUpdate{
			BasePendingProposalID: pendingProposalBase("proposal-base"),
			PendingProposalID:     "proposal-stale",
		})
		if err != nil {
			t.Fatalf("retry stale set: %v", err)
		}
		if loaded := loadRound2Pending(t, manager, actor); loaded.PendingProposalID != "proposal-newer" {
			t.Fatalf("stale set replaced newer pending with %q", loaded.PendingProposalID)
		}
	})

	t.Run("boundary/stale_clear_does_not_remove_newer_set", func(t *testing.T) {
		db := openAISessionMemoryTestDB(t)
		createMemorySession(t, db, 805, 705)
		seedSessionMemory(t, db, 705, 805, 1, "base", SelectedEntities{}, "proposal-base")
		manager := NewAISessionMemoryManager(db, &fixedMemoryTokenEstimator{tokens: 1}, nil)
		actor := memoryActor(705, 805)
		if _, err := manager.Save(context.Background(), actor, 1, MemoryUpdate{PendingProposalID: "proposal-newer"}); err != nil {
			t.Fatalf("set newer pending proposal: %v", err)
		}

		_, err := manager.SaveWithRetry(context.Background(), actor, 1, MemoryUpdate{
			BasePendingProposalID: pendingProposalBase("proposal-base"),
			ClearPendingProposal:  true,
		})
		if err != nil {
			t.Fatalf("retry stale clear: %v", err)
		}
		if loaded := loadRound2Pending(t, manager, actor); loaded.PendingProposalID != "proposal-newer" {
			t.Fatalf("stale clear removed newer pending: %q", loaded.PendingProposalID)
		}
	})

	t.Run("error/missing_base_snapshot_preserves_current_empty_value", func(t *testing.T) {
		db := openAISessionMemoryTestDB(t)
		createMemorySession(t, db, 806, 706)
		seedSessionMemory(t, db, 706, 806, 1, "base", SelectedEntities{}, "proposal-base")
		manager := NewAISessionMemoryManager(db, &fixedMemoryTokenEstimator{tokens: 1}, nil)
		actor := memoryActor(706, 806)
		if _, err := manager.Save(context.Background(), actor, 1, MemoryUpdate{ClearPendingProposal: true}); err != nil {
			t.Fatalf("clear pending proposal: %v", err)
		}

		_, err := manager.SaveWithRetry(context.Background(), actor, 1, MemoryUpdate{PendingProposalID: "unknown-base-set"})
		if err != nil {
			t.Fatalf("retry without base snapshot: %v", err)
		}
		if loaded := loadRound2Pending(t, manager, actor); loaded.PendingProposalID != "" {
			t.Fatalf("missing base snapshot resurrected pending %q", loaded.PendingProposalID)
		}
	})

	t.Run("error/mismatched_base_snapshot_preserves_current_value", func(t *testing.T) {
		db := openAISessionMemoryTestDB(t)
		createMemorySession(t, db, 807, 707)
		seedSessionMemory(t, db, 707, 807, 1, "base", SelectedEntities{}, "proposal-base")
		manager := NewAISessionMemoryManager(db, &fixedMemoryTokenEstimator{tokens: 1}, nil)
		actor := memoryActor(707, 807)
		if _, err := manager.Save(context.Background(), actor, 1, MemoryUpdate{PendingProposalID: "proposal-current"}); err != nil {
			t.Fatalf("set current pending proposal: %v", err)
		}

		_, err := manager.SaveWithRetry(context.Background(), actor, 1, MemoryUpdate{
			BasePendingProposalID: pendingProposalBase("proposal-not-the-base"),
			PendingProposalID:     "proposal-stale",
		})
		if err != nil {
			t.Fatalf("retry with mismatched base: %v", err)
		}
		if loaded := loadRound2Pending(t, manager, actor); loaded.PendingProposalID != "proposal-current" {
			t.Fatalf("mismatched base changed current pending to %q", loaded.PendingProposalID)
		}
	})

	t.Run("error/negative_version_rejects_update_without_mutation", func(t *testing.T) {
		db := openAISessionMemoryTestDB(t)
		createMemorySession(t, db, 808, 708)
		seedSessionMemory(t, db, 708, 808, 1, "base", SelectedEntities{}, "proposal-current")
		manager := NewAISessionMemoryManager(db, &fixedMemoryTokenEstimator{tokens: 1}, nil)
		actor := memoryActor(708, 808)

		_, err := manager.SaveWithRetry(context.Background(), actor, -1, MemoryUpdate{
			BasePendingProposalID: pendingProposalBase("proposal-current"),
			PendingProposalID:     "proposal-invalid",
		})
		if !errors.Is(err, model.ErrInvalidArgument) {
			t.Fatalf("negative-version error = %v, want invalid argument", err)
		}
		if loaded := loadRound2Pending(t, manager, actor); loaded.PendingProposalID != "proposal-current" || loaded.MemoryVersion != 1 {
			t.Fatalf("invalid update mutated memory: %#v", loaded)
		}
	})
}
