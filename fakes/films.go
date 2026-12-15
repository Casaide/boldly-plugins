package fakes

import (
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
)

// Film is one film of the fake library.
type Film struct {
	ID, Name, SortName string
}

// SortName drops a leading article, as Jellyfin does: "The Abyss" sorts as "abyss".
func SortName(name string) string {
	s := strings.ToLower(name)
	for _, a := range []string{"the ", "a ", "an "} {
		if rest, ok := strings.CutPrefix(s, a); ok {
			return rest
		}
	}
	return s
}

// Films is the fake library: a few named films plus generated ones, over 800 in all, across
// # and every letter, sorted by sort name.
func Films() []Film {
	names := []string{"Alien", "Aliens", "The Alibi", "The Abyss", "Brazil", "12 Angry Men", "1917", "Zodiac", "Quiz Show", "X-Men"}
	words := []string{"Amber", "Bright", "Cold", "Dark", "Early", "Far", "Green", "Hollow", "Iron", "Jade", "Kind", "Long", "Midnight",
		"North", "Open", "Pale", "Quiet", "Red", "Silent", "Tall", "Under", "Velvet", "White", "Xeno", "Yellow", "Zero"}
	for _, w := range words {
		for i := 1; i <= 31; i++ {
			names = append(names, fmt.Sprintf("%s River %d", w, i))
		}
	}
	var out []Film
	for _, n := range names {
		sum := md5.Sum([]byte("film:" + n))
		out = append(out, Film{ID: hex.EncodeToString(sum[:]), Name: n, SortName: SortName(n)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].SortName < out[j].SortName })
	return out
}
