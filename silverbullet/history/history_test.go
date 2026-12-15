package history

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Each write keeps what was there, newest first, the last Keep only, private to the user.
func TestStore(t *testing.T) {
	at := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	s := &Store{Dir: t.TempDir(), Keep: 2, Now: func() time.Time { at = at.Add(time.Second); return at }}
	for _, c := range []string{"one\n", "two\n", "three\n"} {
		if _, err := s.Save("Lists/Christmas", c, c+"more\n"); err != nil {
			t.Fatal(err)
		}
	}
	vs := s.List("Lists/Christmas")
	if len(vs) != 2 || vs[0].Preview != "three" || vs[1].Preview != "two" {
		t.Fatalf("versions = %+v", vs)
	}
	if vs[0].After != Sum("three\nmore\n") {
		t.Error("after fingerprint")
	}
	got, err := s.Get("Lists/Christmas", vs[1].ID)
	if err != nil || got != "two\n" {
		t.Errorf("get = %q, %v", got, err)
	}
	if _, err := s.Get("Lists/Christmas", "../x"); !errors.Is(err, ErrNoVersion) {
		t.Errorf("a path as an id: %v", err)
	}
	fi, _ := os.Stat(filepath.Join(s.Dir, "Lists%2FChristmas", vs[0].ID+".md"))
	if fi == nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("version file mode = %v", fi)
	}
	if p := Preview("# Christmas\n\n* [ ] Socks\n- [x] Book\n- Ribbon\n"); p != "Socks · Book · Ribbon" {
		t.Errorf("preview = %q", p)
	}
	if v, _ := s.Save("Empty", "", "x"); v.Preview != "(empty)" {
		t.Errorf("empty preview = %q", v.Preview)
	}
}
