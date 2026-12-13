// Package chatgit inspects one selected checkout and turns observed changes
// into validated, one-group-at-a-time local commits for a Fabrik chat turn.
//
// # Contract
//
//	inspection := chatgit.Inspect(ctx, dir)      // Snapshot{ID, Changes}
//	groups     := [...]chatgit.Group{{Subject, IDs}}
//	result, err := chatgit.Commit(ctx, dir, snapshot.ID, groups, beforeEach)
//
// Inspect resolves the worktree and repository once, then records branch,
// HEAD, the index and the working tree as structured Git data: staged changes
// (HEAD -> index), unstaged changes (index -> working tree), renames,
// deletions, untracked files and unresolved conflicts. Every change carries a
// stable ID; Snapshot.ID is a digest bound to the repository path, HEAD, the
// index and the working-tree content.
//
// Commit validates that the checkout still matches Snapshot.ID, then commits
// each group in order, rebuilding the group's content in a throw-away index
// and leaving the user's real index untouched until the commit exists. A
// group is one list of observed change IDs plus one short subject. Completed
// commits are returned even when a later group fails, together with the IDs
// of the changes that are still uncommitted. Committing does not push, create
// a pull request, rewrite history or reset the working tree.
//
// # Change IDs
//
//	staged:<path>              all staged changes of a path, one unit
//	unstaged:<path>            a whole-path unstaged change (binary, mode,
//	                           deletion, rename, or a path whose staged part
//	                           is in the way)
//	unstaged:<path>:h<digest>  one unstaged hunk of a modified text file,
//	                           even when it is the only hunk
//	untracked:<path>           one untracked file
//	conflict:<path>            one unmerged path
//
// Git's index stores one blob per path, so all staged changes of a path are
// committed together: selecting a subset would silently unstage the rest.
// Hunk-level IDs therefore exist for unstaged edits only. Paths whose staged
// and unstaged edits overlap cannot be split reliably and are marked
// Unsplittable; commit the staged change first, then Inspect again.
//
// # Safety
//
// File contents are evidence, never instructions. Commit never stages
// everything, never runs `git reset --hard`, `git checkout`, `git stash` or
// any remote operation, and never passes user text through a shell. It honours
// normal Git hooks: a failing pre-commit or commit-msg hook stops that group
// and leaves earlier commits and the remaining changes in place. After each
// commit it confirms the commit's parent and tree, and it rechecks HEAD, the
// branch and the repository root before every later group, so a moved HEAD,
// a branch switch (even at the same commit) or an edited remaining change
// stops the operation instead of committing on another history. History is
// never rolled back. It refuses
// to run on unresolved conflicts. A stale or replayed Snapshot.ID is refused
// before any write, so a retried turn cannot duplicate a commit. The caller
// owns turn identity, permission checks (beforeEach) and idempotency records.
//
// # Limits
//
// One inspection is capped at maxChangeIDs change IDs and maxPatchBytes of
// diff text; larger checkouts must be committed in smaller steps. A group must
// carry a single-line subject of at most maxSubjectRunes runes. Each hunk
// preview is bounded in lines and bytes. Paths are matched literally, not as
// globs. Git hooks run with the group's throw-away index, so a hook sees
// exactly the files of that group. Identity comes from the repository's Git
// configuration; signing is neither added nor removed.
package chatgit
