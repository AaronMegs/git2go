package git

import (
	"io/ioutil"
	"os"
	"path"
	"path/filepath"
	"testing"
	"time"
)

func TestStatusFile(t *testing.T) {
	t.Parallel()
	repo := createTestRepo(t)
	defer cleanupTestRepo(t, repo)

	state := repo.State()
	if state != RepositoryStateNone {
		t.Fatal("Incorrect repository state: ", state)
	}

	err := ioutil.WriteFile(path.Join(path.Dir(repo.Workdir()), "hello.txt"), []byte("Hello, World"), 0644)
	checkFatal(t, err)

	status, err := repo.StatusFile("hello.txt")
	checkFatal(t, err)

	if status != StatusWtNew {
		t.Fatal("Incorrect status flags: ", status)
	}
}

func TestStatusList(t *testing.T) {
	t.Parallel()
	repo := createTestRepo(t)
	defer cleanupTestRepo(t, repo)

	// This commits the test repo README, so it doesn't show up in the status list and there's a head to compare to
	seedTestRepo(t, repo)

	err := ioutil.WriteFile(path.Join(path.Dir(repo.Workdir()), "hello.txt"), []byte("Hello, World"), 0644)
	checkFatal(t, err)

	opts := &StatusOptions{}
	opts.Show = StatusShowIndexAndWorkdir
	opts.Flags = StatusOptIncludeUntracked | StatusOptRenamesHeadToIndex | StatusOptSortCaseSensitively

	statusList, err := repo.StatusList(opts)
	checkFatal(t, err)

	entryCount, err := statusList.EntryCount()
	checkFatal(t, err)

	if entryCount != 1 {
		t.Fatal("Incorrect number of status entries: ", entryCount)
	}

	entry, err := statusList.ByIndex(0)
	checkFatal(t, err)
	if entry.Status != StatusWtNew {
		t.Fatal("Incorrect status flags: ", entry.Status)
	}
	if entry.IndexToWorkdir.NewFile.Path != "hello.txt" {
		t.Fatal("Incorrect entry path: ", entry.IndexToWorkdir.NewFile.Path)
	}
}

func TestStatusNothing(t *testing.T) {
	t.Parallel()
	repo := createTestRepo(t)
	defer cleanupTestRepo(t, repo)

	seedTestRepo(t, repo)

	opts := &StatusOptions{
		Show:  StatusShowIndexAndWorkdir,
		Flags: StatusOptIncludeUntracked | StatusOptRenamesHeadToIndex | StatusOptSortCaseSensitively,
	}

	statusList, err := repo.StatusList(opts)
	checkFatal(t, err)

	entryCount, err := statusList.EntryCount()
	checkFatal(t, err)

	if entryCount != 0 {
		t.Fatal("expected no statuses in empty repo")
	}

	_, err = statusList.ByIndex(0)
	if err == nil {
		t.Error("expected error getting status by index")
	}
}

func TestStatusListOptionsTranslation(t *testing.T) {
	t.Parallel()
	repo := createTestRepo(t)
	defer cleanupTestRepo(t, repo)

	seedTestRepo(t, repo)

	workdir := repo.Workdir()
	checkFatal(t, os.WriteFile(filepath.Join(workdir, "untracked.txt"), []byte("untracked\n"), 0644))

	// Historical StatusList behavior: nil options and zero Flags exclude untracked files.
	for _, tc := range []struct {
		name string
		opts *StatusOptions
	}{
		{"nil options", nil},
		{"zero flags", &StatusOptions{Show: StatusShowIndexAndWorkdir}},
	} {
		list, err := repo.StatusList(tc.opts)
		checkFatal(t, err)
		count, err := list.EntryCount()
		checkFatal(t, err)
		list.Free()
		if count != 0 {
			t.Fatalf("%s: expected 0 entries when StatusOptIncludeUntracked is unset, got %d", tc.name, count)
		}
	}

	// StatusOptUpdateIndex alone and StatusOptNoRefresh alone succeed; combining them fails.
	for _, flag := range []StatusOpt{StatusOptUpdateIndex, StatusOptNoRefresh} {
		list, err := repo.StatusList(&StatusOptions{
			Show:  StatusShowIndexAndWorkdir,
			Flags: StatusOptIncludeUntracked | flag,
		})
		checkFatal(t, err)
		list.Free()
	}
	if _, err := repo.StatusList(&StatusOptions{
		Show:  StatusShowIndexAndWorkdir,
		Flags: StatusOptNoRefresh | StatusOptUpdateIndex,
	}); err == nil {
		t.Fatal("expected error combining StatusOptNoRefresh and StatusOptUpdateIndex")
	}
}

func TestStatusListRenames(t *testing.T) {
	t.Parallel()
	repo := createTestRepo(t)
	defer cleanupTestRepo(t, repo)

	seedTestRepo(t, repo)

	workdir := repo.Workdir()
	oldPath := filepath.Join(workdir, "README")
	newPath := filepath.Join(workdir, "README_RENAMED")
	checkFatal(t, os.Rename(oldPath, newPath))

	// Without rename flags, workdir rename is reported as delete + untracked.
	list, err := repo.StatusList(&StatusOptions{
		Show:  StatusShowIndexAndWorkdir,
		Flags: StatusOptIncludeUntracked,
	})
	checkFatal(t, err)
	count, err := list.EntryCount()
	checkFatal(t, err)
	list.Free()
	if count != 2 {
		t.Fatalf("expected 2 entries without rename detection, got %d", count)
	}

	// StatusOptRenamesIndexToWorkdir detects the workdir rename.
	list, err = repo.StatusList(&StatusOptions{
		Show:  StatusShowIndexAndWorkdir,
		Flags: StatusOptIncludeUntracked | StatusOptRenamesIndexToWorkdir,
	})
	checkFatal(t, err)
	count, err = list.EntryCount()
	checkFatal(t, err)
	if count != 1 {
		list.Free()
		t.Fatalf("expected 1 renamed workdir entry, got %d", count)
	}
	entry, err := list.ByIndex(0)
	checkFatal(t, err)
	list.Free()
	if entry.Status != StatusWtRenamed {
		t.Fatalf("expected StatusWtRenamed, got %v", entry.Status)
	}

	// Stage the rename and verify StatusOptRenamesHeadToIndex detects it.
	idx, err := repo.Index()
	checkFatal(t, err)
	defer idx.Free()
	checkFatal(t, idx.RemoveByPath("README"))
	checkFatal(t, idx.AddByPath("README_RENAMED"))
	checkFatal(t, idx.Write())

	list, err = repo.StatusList(&StatusOptions{
		Show:  StatusShowIndexAndWorkdir,
		Flags: StatusOptRenamesHeadToIndex,
	})
	checkFatal(t, err)
	count, err = list.EntryCount()
	checkFatal(t, err)
	if count != 1 {
		list.Free()
		t.Fatalf("expected 1 renamed index entry, got %d", count)
	}
	entry, err = list.ByIndex(0)
	checkFatal(t, err)
	list.Free()
	if entry.Status != StatusIndexRenamed {
		t.Fatalf("expected StatusIndexRenamed, got %v", entry.Status)
	}
}

func TestStatusAndDiffUpdateIndexModes(t *testing.T) {
	t.Parallel()
	repo := createTestRepo(t)
	defer cleanupTestRepo(t, repo)

	seedTestRepo(t, repo)

	readmePath := filepath.Join(repo.Workdir(), "README")
	indexPath := filepath.Join(repo.Path(), "index")

	// Backdate both README and .git/index so that any stat-cache write to
	// .git/index produces a deterministic mtime change without sleeping.
	past := time.Now().Add(-10 * time.Second).Truncate(time.Second)
	checkFatal(t, os.Chtimes(indexPath, past, past))
	touched := past.Add(5 * time.Second)
	checkFatal(t, os.Chtimes(readmePath, touched, touched))

	indexStatBefore, err := os.Stat(indexPath)
	checkFatal(t, err)

	// StatusList with IndexUpdateNone must not touch .git/index.
	list, err := repo.StatusList(&StatusOptions{
		Show:        StatusShowIndexAndWorkdir,
		UpdateIndex: IndexUpdateNone,
	})
	checkFatal(t, err)
	list.Free()

	indexStatAfterStatusNone, err := os.Stat(indexPath)
	checkFatal(t, err)
	if !indexStatAfterStatusNone.ModTime().Equal(indexStatBefore.ModTime()) {
		t.Fatalf("StatusList(IndexUpdateNone) modified .git/index mtime: %v -> %v",
			indexStatBefore.ModTime(), indexStatAfterStatusNone.ModTime())
	}

	// DiffIndexToWorkdir with IndexUpdateNone must not touch .git/index.
	diffOpts, err := DefaultDiffOptions()
	checkFatal(t, err)
	diffOpts.UpdateIndex = IndexUpdateNone
	diff, err := repo.DiffIndexToWorkdir(nil, &diffOpts)
	checkFatal(t, err)
	checkFatal(t, diff.Free())

	indexStatAfterDiffNone, err := os.Stat(indexPath)
	checkFatal(t, err)
	if !indexStatAfterDiffNone.ModTime().Equal(indexStatBefore.ModTime()) {
		t.Fatalf("DiffIndexToWorkdir(IndexUpdateNone) modified .git/index mtime: %v -> %v",
			indexStatBefore.ModTime(), indexStatAfterDiffNone.ModTime())
	}

	// StatusList with IndexUpdateRequired updates .git/index stat cache.
	list, err = repo.StatusList(&StatusOptions{
		Show:        StatusShowIndexAndWorkdir,
		UpdateIndex: IndexUpdateRequired,
	})
	checkFatal(t, err)
	list.Free()

	indexStatAfterStatusReq, err := os.Stat(indexPath)
	checkFatal(t, err)
	if !indexStatAfterStatusReq.ModTime().After(indexStatBefore.ModTime()) {
		t.Fatalf("StatusList(IndexUpdateRequired) did not update .git/index mtime: before=%v after=%v",
			indexStatBefore.ModTime(), indexStatAfterStatusReq.ModTime())
	}

	// Backdate .git/index and bump README again to verify DiffIndexToWorkdir
	// with IndexUpdateRequired updates .git/index.
	checkFatal(t, os.Chtimes(indexPath, past, past))
	touched2 := past.Add(6 * time.Second)
	checkFatal(t, os.Chtimes(readmePath, touched2, touched2))

	diffOpts.UpdateIndex = IndexUpdateRequired
	diff, err = repo.DiffIndexToWorkdir(nil, &diffOpts)
	checkFatal(t, err)
	checkFatal(t, diff.Free())

	indexStatAfterDiffReq, err := os.Stat(indexPath)
	checkFatal(t, err)
	if !indexStatAfterDiffReq.ModTime().After(past) {
		t.Fatalf("DiffIndexToWorkdir(IndexUpdateRequired) did not update .git/index mtime: before=%v after=%v",
			past, indexStatAfterDiffReq.ModTime())
	}

	// StatusOptNoRefresh combined with IndexUpdateRequired must fail.
	if _, err := repo.StatusList(&StatusOptions{
		Show:        StatusShowIndexAndWorkdir,
		Flags:       StatusOptNoRefresh,
		UpdateIndex: IndexUpdateRequired,
	}); err == nil {
		t.Fatal("expected error combining StatusOptNoRefresh and IndexUpdateRequired")
	}

	// Legacy StatusOptUpdateIndex combined with any explicit UpdateIndex mode
	// must fail instead of silently overriding UpdateIndex.
	for _, mode := range []IndexUpdateMode{IndexUpdateNone, IndexUpdateBestEffort, IndexUpdateRequired} {
		if _, err := repo.StatusList(&StatusOptions{
			Show:        StatusShowIndexAndWorkdir,
			Flags:       StatusOptUpdateIndex,
			UpdateIndex: mode,
		}); err == nil {
			t.Fatalf("expected error combining StatusOptUpdateIndex with UpdateIndex=%v", mode)
		} else if !IsErrorClass(err, ErrorClassInvalid) {
			t.Fatalf("expected ErrorClassInvalid for UpdateIndex=%v, got %v", mode, err)
		}
	}

	// Out-of-range IndexUpdateMode must fail cleanly without tripping libgit2 assertions.
	for _, badMode := range []IndexUpdateMode{-1, 99} {
		if _, err := repo.StatusList(&StatusOptions{
			Show:        StatusShowIndexAndWorkdir,
			UpdateIndex: badMode,
		}); err == nil {
			t.Fatalf("StatusList(UpdateIndex=%d) unexpectedly succeeded", badMode)
		} else if !IsErrorClass(err, ErrorClassInvalid) {
			t.Fatalf("StatusList(UpdateIndex=%d) expected ErrorClassInvalid, got %v", badMode, err)
		}

		badDiffOpts, err := DefaultDiffOptions()
		checkFatal(t, err)
		badDiffOpts.UpdateIndex = badMode
		if _, err := repo.DiffIndexToWorkdir(nil, &badDiffOpts); err == nil {
			t.Fatalf("DiffIndexToWorkdir(UpdateIndex=%d) unexpectedly succeeded", badMode)
		} else if !IsErrorClass(err, ErrorClassInvalid) {
			t.Fatalf("DiffIndexToWorkdir(UpdateIndex=%d) expected ErrorClassInvalid, got %v", badMode, err)
		}
		if err := DiffBlobs(nil, "a", nil, "b", &badDiffOpts, nil, DiffDetailFiles); err == nil {
			t.Fatalf("DiffBlobs(UpdateIndex=%d) unexpectedly succeeded", badMode)
		} else if !IsErrorClass(err, ErrorClassInvalid) {
			t.Fatalf("DiffBlobs(UpdateIndex=%d) expected ErrorClassInvalid, got %v", badMode, err)
		}
	}

	// Nil receiver guards must return errors rather than panic.
	var nilList *StatusList
	if _, err := nilList.EntryCount(); err == nil {
		t.Fatal("expected error from (*StatusList)(nil).EntryCount()")
	}
	if _, err := nilList.ByIndex(0); err == nil {
		t.Fatal("expected error from (*StatusList)(nil).ByIndex(0)")
	}
	var nilRepo *Repository
	if _, err := nilRepo.StatusList(nil); err == nil {
		t.Fatal("expected error from (*Repository)(nil).StatusList(nil)")
	}
	if _, err := nilRepo.StatusFile("README"); err == nil {
		t.Fatal("expected error from (*Repository)(nil).StatusFile")
	}
}
