// Package history keeps what a page held before each write, the last few per page, in a
// private folder outside the repository, so any write can be undone.
package history

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/casaide/boldly-plugins/kit/contract"
)

// Keep is how many versions a page keeps when the store does not say.
const Keep = 30

// Store keeps versions under Dir, one folder per page.
type Store struct {
	Dir  string
	Keep int
	Now  func() time.Time

	mu sync.Mutex
}

// ErrNoVersion is a version id the page does not have.
var ErrNoVersion = errors.New("no such version")

// Sum is the fingerprint of content.
func Sum(content string) string {
	h := sha256.Sum256([]byte(content))
	return hex.EncodeToString(h[:12])
}

func (s *Store) dir(page string) string {
	return filepath.Join(s.Dir, strings.ReplaceAll(page, "/", "%2F"))
}

// Save keeps before, what page held until it was replaced by after.
func (s *Store) Save(page, before, after string) (contract.Version, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now
	if s.Now != nil {
		now = s.Now
	}
	at := now()
	d := s.dir(page)
	if err := os.MkdirAll(d, 0o700); err != nil {
		return contract.Version{}, err
	}
	id := strconv.FormatInt(at.UnixNano(), 10)
	for {
		if _, err := os.Stat(filepath.Join(d, id+".md")); err != nil {
			break
		}
		id += "1" // two writes in one nanosecond still get their own
	}
	if err := os.WriteFile(filepath.Join(d, id+".md"), []byte(before), 0o600); err != nil {
		return contract.Version{}, err
	}
	if err := os.WriteFile(filepath.Join(d, id+".after"), []byte(Sum(after)), 0o600); err != nil {
		return contract.Version{}, err
	}
	s.prune(d)
	return version(page, id, before, Sum(after)), nil
}

// prune drops all but the newest Keep versions.
func (s *Store) prune(d string) {
	ids := ids(d)
	keep := s.Keep
	if keep <= 0 {
		keep = Keep
	}
	for _, id := range ids[min(keep, len(ids)):] {
		os.Remove(filepath.Join(d, id+".md"))
		os.Remove(filepath.Join(d, id+".after"))
	}
}

// ids are a folder's version ids, newest first.
func ids(d string) []string {
	ents, _ := os.ReadDir(d)
	var out []string
	for _, e := range ents {
		if id, ok := strings.CutSuffix(e.Name(), ".md"); ok {
			out = append(out, id)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if len(out[i]) != len(out[j]) {
			return len(out[i]) > len(out[j])
		}
		return out[i] > out[j]
	})
	return out
}

// List is a page's versions, newest first.
func (s *Store) List(page string) []contract.Version {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.dir(page)
	out := []contract.Version{}
	for _, id := range ids(d) {
		b, err := os.ReadFile(filepath.Join(d, id+".md"))
		if err != nil {
			continue
		}
		after, _ := os.ReadFile(filepath.Join(d, id+".after"))
		out = append(out, version(page, id, string(b), string(after)))
	}
	return out
}

// Get is what a version holds.
func (s *Store) Get(page, id string) (string, error) {
	if id == "" || strings.ContainsAny(id, `/\.`) {
		return "", fmt.Errorf("version %q: %w", id, ErrNoVersion)
	}
	b, err := os.ReadFile(filepath.Join(s.dir(page), id+".md"))
	if errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("version %q of %s: %w", id, page, ErrNoVersion)
	}
	return string(b), err
}

func version(page, id, content, after string) contract.Version {
	n, _ := strconv.ParseInt(id[:min(19, len(id))], 10, 64)
	preview := Preview(content)
	return contract.Version{ID: id, Page: page, At: time.Unix(0, n), Size: len(content), Preview: preview, After: after}
}

// Preview is what a page holds, briefly: its lines without headings or list markers.
func Preview(content string) string {
	var parts []string
	for _, l := range strings.Split(content, "\n") {
		l = strings.TrimSpace(l)
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		l = strings.TrimLeft(l, "-*+ ")
		for _, box := range []string{"[ ] ", "[x] ", "[X] "} {
			l = strings.TrimPrefix(l, box)
		}
		parts = append(parts, l)
	}
	if len(parts) == 0 {
		if strings.TrimSpace(content) == "" {
			return "(empty)"
		}
		return strings.TrimSpace(content)
	}
	p := strings.Join(parts, " · ")
	if r := []rune(p); len(r) > 140 {
		p = string(r[:139]) + "…"
	}
	return p
}
