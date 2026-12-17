package food

import (
	"maps"
	"strings"
)

// Names are a leaf's stored names: LangDE and LangEN, and LangSource, the
// original name of the database it came from ("Onions, raw"). A de or en
// name belongs to one leaf only (migration 00083); Food.Name is the one in
// the user's language when known, else the other one.
type Names map[string]string

// Keys of Names.
const (
	LangDE     = "de"
	LangEN     = "en"
	LangSource = "source"
)

// NameLang is the language of a profile locale's food names.
func NameLang(locale string) string {
	if strings.HasPrefix(strings.ToLower(locale), LangDE) {
		return LangDE
	}
	return LangEN
}

func otherLang(lang string) string {
	if lang == LangDE {
		return LangEN
	}
	return LangDE
}

// has reports whether name is the stored de or en name.
func (n Names) has(name string) bool { return name == n[LangDE] || name == n[LangEN] }

// merge sets the names of in; an empty one is removed.
func (n Names) merge(in Names) {
	for _, l := range []string{LangDE, LangEN, LangSource} {
		v, ok := in[l]
		if v = strings.TrimSpace(v); v != "" {
			n[l] = v
		} else if ok {
			delete(n, l)
		}
	}
}

// SettleNewNames sets the names and the displayed name of a new leaf for a
// user of lang. A Name that is none of the names that came along is the
// user's own, in lang.
func (f *Food) SettleNewNames(lang string) {
	names := Names{}
	names.merge(f.Names)
	if !names.has(f.Name) {
		names[lang] = f.Name
	}
	if n := names[lang]; n != "" {
		f.Name = n
	}
	f.Names = names
}

// SettleNames merges the names of the edited leaf f into those of old for a
// user of lang: a changed Name is the name in lang, and the displayed name
// follows an edited stored one. A leaf without stored names keeps none until
// it is renamed or given one.
func (f *Food) SettleNames(old *Food, lang string) {
	names := Names{}
	maps.Copy(names, old.Names)
	names.merge(f.Names)
	other := otherLang(lang)
	switch {
	case f.Name != old.Name:
		names[lang] = f.Name
	case names[lang] != "":
		f.Name = names[lang]
	case names[other] != "" && old.Names[other] == old.Name:
		f.Name = names[other]
	}
	if (names[LangDE] != "" || names[LangEN] != "") && !names.has(f.Name) {
		names[lang] = f.Name
	}
	f.Names = names
}

// leafName is one name a leaf goes by; lang is "" when unknown.
type leafName struct{ name, lang string }

// leafNames lists a leaf's de and en names, and its displayed name when that
// is not one of them. The source name is left out: it does not identify a
// food, as different foods can share one database entry.
func leafNames(f *Food) []leafName {
	out := make([]leafName, 0, 2)
	for _, l := range []string{LangDE, LangEN} {
		if n := f.Names[l]; n != "" {
			out = append(out, leafName{n, l})
		}
	}
	if !f.Names.has(f.Name) {
		out = append(out, leafName{f.Name, ""})
	}
	return out
}
