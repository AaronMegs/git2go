package git

import (
	"testing"
	"time"
)

func TestCreateCommitFromStage(t *testing.T) {
	t.Parallel()
	repo := createTestRepo(t)
	defer cleanupTestRepo(t, repo)

	// Configure user for the repo
	cfg, err := repo.Config()
	checkFatal(t, err)
	defer cfg.Free()
	err = cfg.SetString("user.name", "Test User")
	checkFatal(t, err)
	err = cfg.SetString("user.email", "test@example.com")
	checkFatal(t, err)

	// Stage a file
	idx, err := repo.Index()
	checkFatal(t, err)
	err = idx.AddByPath("README")
	checkFatal(t, err)
	err = idx.Write()
	checkFatal(t, err)

	// Create commit from stage
	oid, err := repo.CreateCommitFromStage("initial commit from stage", nil)
	checkFatal(t, err)

	if oid == nil || oid.IsZero() {
		t.Fatal("expected a valid commit OID")
	}

	// Verify the commit
	commit, err := repo.LookupCommit(oid)
	checkFatal(t, err)
	defer commit.Free()

	if commit.Message() != "initial commit from stage" {
		t.Fatalf("expected 'initial commit from stage', got %q", commit.Message())
	}
}

func TestCreateCommitFromStageAllowEmpty(t *testing.T) {
	t.Parallel()
	repo := createTestRepo(t)
	defer cleanupTestRepo(t, repo)

	cfg, err := repo.Config()
	checkFatal(t, err)
	defer cfg.Free()
	err = cfg.SetString("user.name", "Test User")
	checkFatal(t, err)
	err = cfg.SetString("user.email", "test@example.com")
	checkFatal(t, err)

	seedTestRepo(t, repo)

	// Try empty commit without AllowEmptyCommit — should fail
	_, err = repo.CreateCommitFromStage("empty commit", nil)
	if err == nil {
		t.Fatal("expected error for empty commit without AllowEmptyCommit")
	}

	// Try with AllowEmptyCommit
	oid, err := repo.CreateCommitFromStage("empty commit", &CommitCreateOptions{
		AllowEmptyCommit: true,
	})
	checkFatal(t, err)
	if oid == nil || oid.IsZero() {
		t.Fatal("expected a valid commit OID for empty commit")
	}
}

func TestCreateCommitFromStageSignatureValidation(t *testing.T) {
	t.Parallel()
	repo := createTestRepo(t)
	defer cleanupTestRepo(t, repo)

	cfg, err := repo.Config()
	checkFatal(t, err)
	defer cfg.Free()
	checkFatal(t, cfg.SetString("user.name", "Default User"))
	checkFatal(t, cfg.SetString("user.email", "default@example.com"))

	seedTestRepo(t, repo)

	// Invalid author signature (empty name/email) must return an error instead
	// of silently falling back to the repository's default signature.
	if _, err := repo.CreateCommitFromStage("invalid author", &CommitCreateOptions{
		AllowEmptyCommit: true,
		Author:           &Signature{Name: "", Email: "", When: time.Now()},
	}); err == nil {
		t.Fatal("expected error for invalid Author signature")
	}

	// Invalid committer signature must also return an error.
	if _, err := repo.CreateCommitFromStage("invalid committer", &CommitCreateOptions{
		AllowEmptyCommit: true,
		Committer:        &Signature{Name: "", Email: "", When: time.Now()},
	}); err == nil {
		t.Fatal("expected error for invalid Committer signature")
	}

	// Explicit valid author and committer signatures are preserved.
	when := time.Unix(1700000000, 0).UTC()
	oid, err := repo.CreateCommitFromStage("explicit sigs", &CommitCreateOptions{
		AllowEmptyCommit: true,
		Author:           &Signature{Name: "Alice", Email: "alice@example.com", When: when},
		Committer:        &Signature{Name: "Bob", Email: "bob@example.com", When: when},
	})
	checkFatal(t, err)

	commit, err := repo.LookupCommit(oid)
	checkFatal(t, err)
	defer commit.Free()
	if commit.Author().Name != "Alice" || commit.Author().Email != "alice@example.com" {
		t.Fatalf("unexpected author: %+v", commit.Author())
	}
	if commit.Committer().Name != "Bob" || commit.Committer().Email != "bob@example.com" {
		t.Fatalf("unexpected committer: %+v", commit.Committer())
	}

	var nilRepo *Repository
	if _, err := nilRepo.CreateCommitFromStage("nil repo", nil); !IsErrorClass(err, ErrorClassInvalid) {
		t.Fatalf("expected ErrorClassInvalid for nil repository, got %v", err)
	}
}
