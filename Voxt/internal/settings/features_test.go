package settings

import (
	"encoding/json"
	"reflect"
	"testing"
)

// TestCardSizeClamp: the shared saved card size keeps its meaning with the
// fill size added: 0 to 3 read back as stored, anything outside clamps.
func TestCardSizeClamp(t *testing.T) {
	for step, want := range []int{0, 1, 2, 3, 3, 0} {
		value := []int{0, 1, 2, 3, 9, -1}[step]
		f := Features{CardSizes: map[string]int{CardWidthKey: value}}
		if got := f.CardSize("rewrite"); got != want {
			t.Errorf("size %d reads as %d, want %d", value, got, want)
		}
	}
}

// TestLegacyCardSizesMigrateInOrder: the first old per-feature value in
// Transcribe, Translate, Rewrite order becomes the one shared size. After
// that first migration only the shared value remains.
func TestLegacyCardSizesMigrateInOrder(t *testing.T) {
	for _, test := range []struct {
		name  string
		sizes map[string]int
		want  int
	}{
		{name: "all three", sizes: map[string]int{"rewrite": 0, "translate": 1, "transcribe": 2}, want: 2},
		{name: "translate and rewrite", sizes: map[string]int{"rewrite": 3, "translate": 1}, want: 1},
		{name: "rewrite only", sizes: map[string]int{"rewrite": 0}, want: 0},
		{name: "legacy wins during migration", sizes: map[string]int{CardWidthKey: 2, "transcribe": 0}, want: 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := Features{CardSizes: test.sizes}
			migrateCardWidth(&f)
			for _, kind := range cardWidthKinds {
				if got := f.CardSize(kind); got != test.want {
					t.Errorf("%s: size %d, want the shared %d", kind, got, test.want)
				}
			}
			for _, kind := range cardWidthKinds {
				if _, ok := f.CardSizes[kind]; ok {
					t.Errorf("legacy %s size remains: %v", kind, f.CardSizes)
				}
			}
		})
	}
}

// TestLegacyCardWidthsMigrateToOneWidth keeps the old heights while folding
// the widths. The migration is idempotent, so a restart cannot resurrect a
// per-feature width.
func TestLegacyCardWidthsMigrateToOneWidth(t *testing.T) {
	data := []byte(`{"version":8,"features":{"cardFrames":{
		"transcribe":{"w":500,"h":100},
		"translate":{"w":600,"h":110},
		"rewrite":{"w":700,"h":120},
		"recording":{"h":90}
	}}}`)
	got, err := Migrate(data)
	if err != nil {
		t.Fatal(err)
	}
	if shared := got.Features.CardFrames[CardWidthKey]; shared.W != 500 || shared.H != 90 {
		t.Fatalf("shared frame = %+v, want the first legacy width 500 and recording height 90", shared)
	}
	for kind, height := range map[string]int{"transcribe": 100, "translate": 110, "rewrite": 120} {
		frame := got.Features.CardFrames[kind]
		if frame.W != 0 || frame.H != height {
			t.Errorf("%s frame = %+v, want only height %d", kind, frame, height)
		}
	}
	encoded, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	again, err := Migrate(encoded)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, again) {
		t.Fatalf("migration is not idempotent:\nfirst: %+v\nagain: %+v", got, again)
	}
}

// TestCleanWhen: each clean-up choice survives a save and a load, and
// documents from before the choice keep their meaning: cleanAfterStop
// true is After Stop, false or absent the default (with the head start).
func TestCleanWhen(t *testing.T) {
	for _, when := range []string{CleanAhead, CleanTurns, CleanAtStop} {
		s := Defaults()
		s.Features.Transcribe.SetCleanWhen(when)
		data, err := json.Marshal(s)
		if err != nil {
			t.Fatal(err)
		}
		m, err := Migrate(data)
		if err != nil || m.Features.Transcribe.CleanWhen() != when {
			t.Errorf("%s: read back %q, %v", when, m.Features.Transcribe.CleanWhen(), err)
		}
	}
	for doc, want := range map[string]string{
		`{"version":3}`: CleanAhead,
		`{"version":3,"features":{"transcribe":{"enhance":true,"cleanup":true}}}`:                        CleanAhead,
		`{"version":3,"features":{"transcribe":{"enhance":true,"cleanup":true,"cleanAfterStop":false}}}`: CleanAhead,
		`{"version":3,"features":{"transcribe":{"enhance":true,"cleanup":true,"cleanAfterStop":true}}}`:  CleanAtStop,
	} {
		s, err := Migrate([]byte(doc))
		if err != nil || s.Features.Transcribe.CleanWhen() != want {
			t.Errorf("%s: %q, want %q (%v)", doc, s.Features.Transcribe.CleanWhen(), want, err)
		}
	}
}

func TestTaskPermissionMigration(t *testing.T) {
	for _, doc := range []string{`{}`, `{"features":{"taskAsk":false}}`, `{"features":{"taskAsk":true}}`, `{"features":{"taskPermission":"unknown"}}`} {
		s, err := Migrate([]byte(doc))
		if err != nil || s.Features.TaskPermission != TaskAutomatic || !s.Features.TasksOn || s.Features.TaskTold {
			t.Fatalf("%s: %+v %v", doc, s.Features, err)
		}
	}
	for _, mode := range []string{TaskAutomatic, TaskCritical, TaskAll} {
		s := Defaults()
		s.Features.TaskPermission = mode
		b, err := json.Marshal(s)
		if err != nil {
			t.Fatal(err)
		}
		got, err := Migrate(b)
		if err != nil || got.Features.TaskPermission != mode {
			t.Fatalf("%s: %v", mode, err)
		}
	}
}

func TestExplicitTaskOptOut(t *testing.T) {
	s := Defaults()
	s.Features.TasksOn = false
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Migrate(b)
	if err != nil || got.Features.TasksOn {
		t.Fatalf("explicit opt-out lost: %v", err)
	}
}

// The switch for the Chrome extension became the choice of the browser for
// sites that need an account.
func TestTaskAccountMigration(t *testing.T) {
	for doc, want := range map[string]string{
		`{}`: "",
		`{"version":4,"features":{"taskExtension":false}}`:                       "",
		`{"version":4,"features":{"taskExtension":true}}`:                        TaskAccountChrome,
		`{"version":4,"features":{"taskExtension":true,"taskAccount":"voxt"}}`:   "voxt",
		`{"version":4,"features":{"taskExtension":true,"taskAccount":"chrome"}}`: TaskAccountChrome,
	} {
		s, err := Migrate([]byte(doc))
		if err != nil || s.Features.TaskAccount != want {
			t.Errorf("%s: %q %v", doc, s.Features.TaskAccount, err)
		}
	}
}
