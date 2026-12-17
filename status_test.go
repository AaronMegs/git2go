package git

import (
	"io/ioutil"
	"os"
	"path"
	"path/filepath"
	"testing"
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
