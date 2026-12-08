package main

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/sreenivas-sadhu-prabhakara/roc-mca-annual-compliance-calendar/internal/mca"
)

func TestOpenStoreOnAMissingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "register.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	if !filepath.IsAbs(store.Path()) {
		t.Errorf("Path() = %q, want an absolute path the user can find", store.Path())
	}
	var count int
	store.Read(func(r *mca.Register) { count = len(r.Entities) })
	if count != 0 {
		t.Errorf("a missing file loaded %d entities", count)
	}
	// Nothing is created until something is saved, so running the tool to look
	// at it leaves nothing behind.
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("OpenStore created %s before anything was saved", path)
	}
}

func TestOpenStoreOnAnEmptyFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "register.json")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatalf("writing an empty file: %v", err)
	}
	store, err := OpenStore(path)
	if err != nil {
		t.Fatalf("an empty file should load as an empty register: %v", err)
	}
	var tiers mca.Tiers
	store.Read(func(r *mca.Register) { tiers = r.Tiers })
	if tiers != mca.DefaultTiers() {
		t.Errorf("tiers = %+v, want the defaults", tiers)
	}
}

func TestOpenStoreRefusesRubbishAndNamesTheFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "register.json")
	if err := os.WriteFile(path, []byte("this is not JSON"), 0o600); err != nil {
		t.Fatalf("writing: %v", err)
	}
	_, err := OpenStore(path)
	if err == nil {
		t.Fatal("OpenStore accepted a file that is not JSON")
	}
	// The message has to name the file, because the user has to know which one
	// to go and look at.
	if !strings.Contains(err.Error(), path) {
		t.Errorf("the error does not name the file: %v", err)
	}
}

func TestWriteSavesAtomicallyAndRoundTrips(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "register.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}

	if err := store.Write(func(r *mca.Register) error {
		r.Practice = mca.Practice{Name: "Rao & Associates"}
		_, err := r.PutEntity(mca.Entity{Name: "Acme Widgets Private Limited", Kind: mca.KindPrivate,
			IncorporatedOn: mca.MustParseDate("2019-06-01"), DINHolders: 2})
		return err
	}); err != nil {
		t.Fatalf("Write: %v", err)
	}
	if err := store.Write(func(r *mca.Register) error {
		_, err := r.PutFiling(mca.Filing{Entity: "acme-widgets-private-limited", Form: mca.FormAOC4,
			Period: "2025-26", Status: mca.StatusFiled, On: mca.MustParseDate("2026-10-20"), SRN: "X1"})
		return err
	}); err != nil {
		t.Fatalf("Write: %v", err)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("the data file was not created: %v", err)
	}
	// The register holds other people's companies and how far behind they are.
	// Only its owner reads it.
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("the data file is mode %o, want 600", perm)
	}

	// No temporary file is left behind.
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("reading the directory: %v", err)
	}
	for _, entry := range entries {
		if strings.Contains(entry.Name(), ".tmp-") {
			t.Errorf("a temporary file was left behind: %s", entry.Name())
		}
	}

	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading back: %v", err)
	}
	var check map[string]any
	if err := json.Unmarshal(content, &check); err != nil {
		t.Fatalf("the saved file is not valid JSON: %v", err)
	}

	reopened, err := OpenStore(path)
	if err != nil {
		t.Fatalf("reopening: %v", err)
	}
	reopened.Read(func(r *mca.Register) {
		if r.Practice.Name != "Rao & Associates" {
			t.Errorf("the practice did not survive: %+v", r.Practice)
		}
		if len(r.Entities) != 1 || r.Entities[0].DINHolders != 2 {
			t.Fatalf("the entity came back as %+v", r.Entities)
		}
		// A date has to survive as a date, which is the thing most likely to
		// break across a save.
		if r.Entities[0].IncorporatedOn != mca.MustParseDate("2019-06-01") {
			t.Errorf("the incorporation date came back as %s", r.Entities[0].IncorporatedOn)
		}
		if len(r.Filings) != 1 || r.Filings[0].On != mca.MustParseDate("2026-10-20") {
			t.Errorf("the filing came back as %+v", r.Filings)
		}
	})
}

func TestWriteSavesNothingWhenTheEditFails(t *testing.T) {
	path := filepath.Join(t.TempDir(), "register.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	sentinel := errors.New("no")
	if err := store.Write(func(r *mca.Register) error {
		r.Practice.Name = "should not be saved"
		return sentinel
	}); !errors.Is(err, sentinel) {
		t.Fatalf("Write returned %v, want the edit's own error", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("a failed edit wrote the data file")
	}
}

func TestStoreIsSafeUnderConcurrentUse(t *testing.T) {
	// The interface fires several requests at once on load, so reads and
	// writes overlap. Run with -race to make this mean something.
	path := filepath.Join(t.TempDir(), "register.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(2)
		go func(n int) {
			defer wg.Done()
			_ = store.Write(func(r *mca.Register) error {
				_, err := r.PutEntity(mca.Entity{
					Name:           "Client " + string(rune('A'+n%26)),
					Kind:           mca.KindPrivate,
					IncorporatedOn: mca.MustParseDate("2020-04-01"),
				})
				return err
			})
		}(i)
		go func() {
			defer wg.Done()
			store.Read(func(r *mca.Register) {
				_ = r.BuildPortfolio(mca.Today())
				_ = r.Agenda(mca.Today(), 45)
			})
		}()
	}
	wg.Wait()

	reopened, err := OpenStore(path)
	if err != nil {
		t.Fatalf("the file did not survive concurrent writes: %v", err)
	}
	reopened.Read(func(r *mca.Register) {
		if len(r.Entities) == 0 {
			t.Error("nothing was saved")
		}
	})
}

func TestOpenStoreRefusesAPathThatCannotBeWritten(t *testing.T) {
	// A data file inside a directory that is actually a file cannot be saved,
	// and the user should be told rather than losing the edit silently.
	dir := t.TempDir()
	blocker := filepath.Join(dir, "not-a-directory")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatalf("writing: %v", err)
	}
	store, err := OpenStore(filepath.Join(blocker, "register.json"))
	if err != nil {
		// Refusing at open time is also acceptable.
		return
	}
	if err := store.Write(func(r *mca.Register) error {
		r.Practice.Name = "x"
		return nil
	}); err == nil {
		t.Fatal("Write reported success for a path it cannot write")
	}
}
