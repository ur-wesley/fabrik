package issuestore

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
)

// claimRaceRounds and claimRaceWorkers size the contention. Sixteen racers on
// one issue is enough to expose a read-then-write claim that is not atomic,
// because every racer sees the same "open" row before any update commits.
const (
	claimRaceRounds  = 10
	claimRaceWorkers = 16
)

// openRaceStore opens a fresh issue store in its own temporary repo root.
func openRaceStore(t *testing.T, ctx context.Context) (*Store, string) {
	t.Helper()
	root := t.TempDir()
	st, err := Open(ctx, root)
	if err != nil {
		t.Fatalf("Open(%s): %v", root, err)
	}
	t.Cleanup(func() { closeQuiet(st) })
	return st, root
}

// TestClaimRaceSingleWinner is the atomicity fence for Claim: in every round,
// sixteen agents claim one open issue from a start barrier. Exactly one may win,
// the stored row must belong to that winner, and the issue must be in the store's
// in-progress state ("active") and no longer ready.
func TestClaimRaceSingleWinner(t *testing.T) {
	ctx := context.Background()

	for round := 0; round < claimRaceRounds; round++ {
		t.Run(fmt.Sprintf("round_%02d", round), func(t *testing.T) {
			runClaimRound(t, ctx, round)
		})
	}
}

// runClaimRound creates one open issue, races claimRaceWorkers claimants for it,
// and checks that exactly one winner took it atomically.
func runClaimRound(t *testing.T, ctx context.Context, round int) {
	t.Helper()
	st, _ := openRaceStore(t, ctx)
	issue, err := st.Create(ctx, CreateInput{Title: fmt.Sprintf("race %d", round), Kind: "task"})
	if err != nil {
		t.Fatalf("create issue: %v", err)
	}

	claimedBy := raceClaims(t, ctx, st, issue.ID)
	if len(claimedBy) != 1 {
		t.Fatalf("issue %s was claimed by %d agents %v, want exactly 1", issue.ID, len(claimedBy), claimedBy)
	}
	winner := claimedBy[0]

	checkStoredClaim(t, ctx, st, issue.ID, winner)
	checkLateClaim(t, ctx, st, issue.ID, winner)
}

// raceClaims starts claimRaceWorkers claimants behind one barrier and returns
// the actors whose claim succeeded.
func raceClaims(t *testing.T, ctx context.Context, st *Store, issueID string) []string {
	t.Helper()
	var (
		start    = make(chan struct{})
		winners  = make(chan string, claimRaceWorkers)
		failures = make(chan string, claimRaceWorkers)
		wg       sync.WaitGroup
	)
	wg.Add(claimRaceWorkers)
	for worker := 0; worker < claimRaceWorkers; worker++ {
		actor := fmt.Sprintf("worker-%02d", worker)
		go func(actor string) {
			defer wg.Done()
			<-start
			claimOne(ctx, st, issueID, actor, winners, failures)
		}(actor)
	}

	close(start)
	wg.Wait()
	close(winners)
	close(failures)

	for failure := range failures {
		t.Error(failure)
	}
	claimedBy := make([]string, 0, claimRaceWorkers)
	for winner := range winners {
		claimedBy = append(claimedBy, winner)
	}
	return claimedBy
}

// claimOne makes one claim attempt and reports the result on the winner or
// failure channel.
func claimOne(
	ctx context.Context, st *Store, issueID, actor string, winners, failures chan<- string,
) {
	claimed, claimErr := st.Claim(ctx, issueID, actor)
	if claimErr != nil {
		var lost *ErrClaimLost
		var status *ErrIssueStatus
		if !errors.As(claimErr, &lost) && !errors.As(claimErr, &status) {
			failures <- fmt.Sprintf("%s: unexpected claim error: %v", actor, claimErr)
		}
		return
	}
	if claimed.Assignee == nil || *claimed.Assignee != actor {
		failures <- fmt.Sprintf("%s: claim returned assignee %v", actor, claimed.Assignee)
	}
	winners <- actor
}

// checkStoredClaim asserts the returned and stored rows both carry the winner
// in the store's in-progress state, with no ready flag left behind.
func checkStoredClaim(t *testing.T, ctx context.Context, st *Store, issueID, winner string) {
	t.Helper()
	stored, err := st.Get(ctx, issueID)
	if err != nil {
		t.Fatalf("get claimed issue: %v", err)
	}
	if stored.Status != "active" {
		t.Errorf("status = %q, want %q (the store's in-progress state)", stored.Status, "active")
	}
	if stored.Status == "open" {
		t.Error("status is still open after a successful claim")
	}
	if stored.Assignee == nil || *stored.Assignee != winner {
		t.Errorf("assignee = %v, want %q", stored.Assignee, winner)
	}
	if stored.Ready {
		t.Error("a claimed issue is still ready for another agent")
	}
	if stored.StartedAt == nil || *stored.StartedAt == "" {
		t.Error("a claimed issue has no started_at")
	}

	// The stored row, not just the returned struct, carries the winner.
	var (
		status   string
		assignee string
	)
	if scanErr := st.DB.QueryRowContext(ctx,
		`SELECT status, COALESCE(assignee, '') FROM issues WHERE id = ?`, issueID,
	).Scan(&status, &assignee); scanErr != nil {
		t.Fatalf("read stored issue: %v", scanErr)
	}
	if status != "active" || assignee != winner {
		t.Errorf("stored row status=%q assignee=%q, want active/%q", status, assignee, winner)
	}
}

// checkLateClaim asserts a later claim cannot steal an already active issue.
func checkLateClaim(t *testing.T, ctx context.Context, st *Store, issueID, winner string) {
	t.Helper()
	latecomer := "late-comer"
	if _, lateErr := st.Claim(ctx, issueID, latecomer); lateErr == nil {
		t.Fatal("a second claim of an active issue succeeded")
	}
	afterLate, err := st.Get(ctx, issueID)
	if err != nil {
		t.Fatalf("get after late claim: %v", err)
	}
	if afterLate.Assignee == nil || *afterLate.Assignee != winner {
		t.Errorf("late claim changed the assignee to %v, want %q", afterLate.Assignee, winner)
	}
}

// TestClaimNextRaceSingleWinner runs the claim-next path under the same
// contention: several ready issues, one racer per issue at most, and no issue
// may be handed to two agents.
func TestClaimNextRaceSingleWinner(t *testing.T) {
	ctx := context.Background()
	st, _ := openRaceStore(t, ctx)

	const issues = 4
	ids := make(map[string]bool, issues)
	for i := 0; i < issues; i++ {
		created, err := st.Create(ctx, CreateInput{Title: fmt.Sprintf("next %d", i), Kind: "task"})
		if err != nil {
			t.Fatalf("create issue %d: %v", i, err)
		}
		ids[created.ID] = true
	}

	const racers = claimRaceWorkers
	var (
		start   = make(chan struct{})
		mu      sync.Mutex
		claimed = map[string]string{}
		wg      sync.WaitGroup
	)
	wg.Add(racers)
	for worker := 0; worker < racers; worker++ {
		actor := fmt.Sprintf("next-worker-%02d", worker)
		go func(actor string) {
			defer wg.Done()
			<-start
			issue, claimErr := st.ClaimNext(ctx, actor)
			if claimErr != nil {
				if errors.Is(claimErr, ErrNoReady) {
					return
				}
				var lost *ErrClaimLost
				if errors.As(claimErr, &lost) {
					return
				}
				var status *ErrIssueStatus
				if errors.As(claimErr, &status) {
					return
				}
				t.Errorf("%s: unexpected claim-next error: %v", actor, claimErr)
				return
			}
			mu.Lock()
			defer mu.Unlock()
			if previous, ok := claimed[issue.ID]; ok {
				t.Errorf("issue %s was claimed twice: %s and %s", issue.ID, previous, actor)
			}
			claimed[issue.ID] = actor
		}(actor)
	}
	close(start)
	wg.Wait()

	if len(claimed) == 0 {
		t.Fatal("no racer claimed a ready issue")
	}
	if len(claimed) > issues {
		t.Fatalf("claimed %d issues, only %d exist", len(claimed), issues)
	}

	for id, actor := range claimed {
		if !ids[id] {
			t.Errorf("claim-next returned an unknown issue %s", id)
		}
		stored, err := st.Get(ctx, id)
		if err != nil {
			t.Fatalf("get %s: %v", id, err)
		}
		if stored.Status != "active" {
			t.Errorf("%s status = %q, want active", id, stored.Status)
		}
		if stored.Assignee == nil || *stored.Assignee != actor {
			t.Errorf("%s assignee = %v, want %q", id, stored.Assignee, actor)
		}
	}
}
