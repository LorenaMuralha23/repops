package plan

import (
	"reflect"
	"strconv"
	"testing"

	"github.com/LorenaMuralha23/repops/internal/core/model"
)

func repo(id int64, visibility string) model.RepoSnapshot {
	return model.RepoSnapshot{ID: id, Owner: "o", Name: "r" + strconv.FormatInt(id, 10), Visibility: visibility}
}

// mixed has three repositories eligible for every operation used here to
// reach private or delete, plus one skipped when the target is private.
func mixed() []model.RepoSnapshot {
	return []model.RepoSnapshot{repo(4, "PUBLIC"), repo(2, "PRIVATE"), repo(3, "PUBLIC"), repo(1, "PUBLIC")}
}

func TestNewPreviewPartitions(t *testing.T) {
	p := NewPreview(ChangeVisibility(Private), mixed())
	var ids []int64
	var skips []SkipReason
	for _, i := range p.Items() {
		ids = append(ids, i.Repo.ID)
		skips = append(skips, i.Skip)
		if i.Eligible() != (i.Skip == NotSkipped) {
			t.Errorf("repository %d: Eligible = %v with skip %q", i.Repo.ID, i.Eligible(), i.Skip)
		}
	}
	if !reflect.DeepEqual(ids, []int64{4, 2, 3, 1}) {
		t.Errorf("order = %v, want the selected order", ids)
	}
	if !reflect.DeepEqual(skips, []SkipReason{NotSkipped, SkipAlreadyPrivate, NotSkipped, NotSkipped}) {
		t.Errorf("skips = %v", skips)
	}
	if p.EligibleCount() != 3 || !p.HasEligible() || p.Operation() != ChangeVisibility(Private) {
		t.Errorf("count %d, has %v, operation %v", p.EligibleCount(), p.HasEligible(), p.Operation())
	}
}

func TestConfirmAnswers(t *testing.T) { // BR-04, plan §3 and A-5; AC-21 (answer part)
	// mixed(): 4 eligible for a deletion, 3 for make private, 1 for make public.
	number := []Operation{Delete(), DeleteWithCopy("d")}
	for _, op := range number {
		checkAnswers(t, op,
			[]string{"4", "4\n", "4\r\n", " 4 ", "\t4\t\r\n", "4\r"},
			[]string{"", "\n", "\r\n", " ", "3", "5", "0", "+4", "-4", "4.0", "04", "4 4", "four", "y", "yes",
				"4x", "4,", "0x4", "4\n4",
				"\u0664",  // ARABIC-INDIC DIGIT FOUR
				"\uff14",  // FULLWIDTH DIGIT FOUR
				"4\u200b", // zero width space is not white space
				"\u2463"}) // CIRCLED DIGIT FOUR
	}
	checkAnswers(t, ChangeVisibility(Public),
		[]string{"1", "1\r\n", "  1"},
		[]string{"", "4", "y", "yes", "+1", "1.0", "01"})
	checkAnswers(t, ChangeVisibility(Private),
		[]string{"y", "Y", "yes", "YES", "Yes", "yEs", "yeS", "YEs", "yES", "YeS", "y\n", "yes\r\n"},
		[]string{"", "\n", "n", "no", "3", "ye", "yess", "y es", "yes please", "yy",
			" y", "y ", "yes\t", "\nyes", "y\r", "yes\n\n", "yes\r\r\n",
			"ye\u017f",           // LATIN SMALL LETTER LONG S folds to "s"
			"\uff59\uff45\uff53", // fullwidth "yes"
			"y\u0435s",           // CYRILLIC SMALL LETTER IE
			"\u0443es"})          // CYRILLIC SMALL LETTER U
}

func checkAnswers(t *testing.T, op Operation, accepted, refused []string) {
	t.Helper()
	p := NewPreview(op, mixed())
	for _, answer := range accepted {
		c, ok := p.Confirm(answer)
		if !ok {
			t.Errorf("%v %v: %+q refused, want accepted", op.Kind(), op.Target(), answer)
			continue
		}
		if c.Operation() != op || !reflect.DeepEqual(c.Items(), p.Items()) {
			t.Errorf("%v %v: %+q gave %+v, want the previewed operation and items", op.Kind(), op.Target(), answer, c)
		}
	}
	for _, answer := range refused {
		c, ok := p.Confirm(answer)
		if ok || !reflect.DeepEqual(c, Confirmed{}) {
			t.Errorf("%v %v: %+q = (%+v, %v), want refused with the zero value", op.Kind(), op.Target(), answer, c, ok)
		}
	}
}

func TestConfirmRefusesNothingToConfirm(t *testing.T) { // FR-39, BR-21; S-1
	allPrivate := []model.RepoSnapshot{repo(1, "PRIVATE"), repo(2, "PRIVATE")}
	cases := []struct {
		name     string
		op       Operation
		selected []model.RepoSnapshot
	}{
		{"empty delete", Delete(), nil},
		{"empty make public", ChangeVisibility(Public), []model.RepoSnapshot{}},
		{"all skipped", ChangeVisibility(Private), allPrivate},
		{"unset operation", Operation{}, mixed()},
		{"copy without a folder", DeleteWithCopy(""), mixed()},
		{"zero preview", Operation{}, nil},
	}
	answers := []string{"0", "1", "2", "4", "y", "yes", ""}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := NewPreview(tc.op, tc.selected)
			for _, answer := range answers {
				if c, ok := p.Confirm(answer); ok || !reflect.DeepEqual(c, Confirmed{}) {
					t.Errorf("answer %q accepted: %+v", answer, c)
				}
			}
		})
	}
	if NewPreview(ChangeVisibility(Private), allPrivate).HasEligible() {
		t.Error("HasEligible = true with every repository skipped")
	}
}

func TestZeroConfirmed(t *testing.T) {
	var c Confirmed
	if c.Operation().Kind() != KindUnset || len(c.Items()) != 0 {
		t.Errorf("zero Confirmed = %+v", c)
	}
}

func TestPreviewAndConfirmedAreImmutable(t *testing.T) { // ADR-0002 item 3, AC-24
	selected := mixed()
	p := NewPreview(Delete(), selected)
	want := p.Items()

	selected[0] = repo(99, "PUBLIC")
	if !reflect.DeepEqual(p.Items(), want) {
		t.Fatal("changing the selected slice changed the preview")
	}
	p.Items()[0] = Item{Repo: repo(98, "PUBLIC")}
	if !reflect.DeepEqual(p.Items(), want) {
		t.Fatal("changing Preview.Items changed the preview")
	}
	c, ok := p.Confirm("4")
	if !ok {
		t.Fatal("refused")
	}
	// Even a write inside the package to the preview leaves the set alone.
	p.items[1] = Item{Repo: repo(97, "PUBLIC")}
	if !reflect.DeepEqual(c.Items(), want) {
		t.Fatal("changing the preview changed the confirmed set")
	}
	c.Items()[0] = Item{Repo: repo(96, "PUBLIC")}
	if !reflect.DeepEqual(c.Items(), want) {
		t.Fatal("changing Confirmed.Items changed the confirmed set")
	}
}

// Duplicate and zero identifiers are kept: the execution refuses them and must
// be able to report every repository handed over (plan §3, UC-06 §4.1).
func TestPreviewKeepsBadIdentifiers(t *testing.T) {
	p := NewPreview(Delete(), []model.RepoSnapshot{repo(1, "PUBLIC"), repo(1, "PUBLIC"), repo(0, "PUBLIC")})
	c, ok := p.Confirm("3")
	if !ok || len(c.Items()) != 3 {
		t.Fatalf("confirmed = %+v, %v", c, ok)
	}
}
