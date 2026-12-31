package knowledge

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"laytrace/internal/diagram"
)

func get(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestIdentity(t *testing.T) {
	var snap snapshot
	if snap.sameIdentity(record{"identifiers": []any{"primary-db"}}, record{"identifiers": []any{"primary-db-copy"}}, true) {
		t.Fatal("distinct storage reused an ID")
	}
	snap.old.Files = map[string]string{"old.go": "abc:", "other.go": "abc:"}
	snap.current.Files = map[string]string{"other.go": "abc:"}
	before := record{"evidence": []any{record{"file": "old.go"}}}
	after := record{"evidence": []any{record{"file": "other.go"}}}
	if snap.sameIdentity(before, after, true) {
		t.Fatal("mistook a preexisting duplicate for a rename")
	}
	snap.current.Files["moved.go"] = "abc:"
	moved := record{"evidence": []any{record{"file": "moved.go", "symbol": "chargeCard"}}}
	original := record{"evidence": []any{record{"file": "old.go", "symbol": "chargeCard"}}}
	if !snap.sameIdentity(original, moved, true) || !snap.sameIdentity(moved, moved, true) {
		t.Fatal("lost a matching symbol after a move")
	}
	if snap.sameIdentity(original, before, true) {
		t.Fatal("accepted a missing symbol based on filename alone")
	}
}

func TestReplacementInSameFilePreservesManualWork(t *testing.T) {
	for _, tc := range []struct {
		name, base, replacement string
		conflict                bool
	}{
		{"path only", sample, "Email sender", true},
		{"changed symbol", strings.Replace(sample, `"file":"consumer.go"`,
			`"file":"api.go","basis":"observed"},{"file":"consumer.go","symbol":"chargeCard"`, 1), "Email sender", true},
		{"stable identifier", strings.Replace(sample, `"id":"b"`, `"id":"b","identifiers":["billing-worker"]`, 1), "Billing worker", false},
		{"stable symbol", strings.Replace(sample, `"file":"consumer.go"`, `"file":"consumer.go","symbol":"chargeCard"`, 1), "Billing worker", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := project(t, false)
			dir := filepath.Join(p.root, ".laytrace")
			candidate := filepath.Join(dir, "local", "candidate.json")
			write(t, p.root, "consumer.go", "func chargeCard() {}")
			write(t, dir, "local/candidate.json", tc.base)
			if _, err := p.Publish(candidate, check(t, p, candidate).Revision); err != nil {
				t.Fatal(err)
			}
			edited := strings.Replace(tc.base, `"name":"Consumer"`, `"name":"Consumer","description":"Charges credit cards"`, 1)
			write(t, dir, shared, edited)
			next := strings.Replace(tc.base, "Consumer", tc.replacement, 1)
			if tc.conflict {
				write(t, p.root, "consumer.go", "func sendEmail() {}")
				next = strings.Replace(next, "chargeCard", "sendEmail", 1)
			} else {
				write(t, p.root, "consumer.go", "func chargeCard() { charge() }")
			}
			write(t, dir, "local/candidate.json", next)
			r, err := p.Publish(candidate, check(t, p, candidate).Revision)
			got := string(get(t, filepath.Join(dir, shared)))
			if tc.conflict {
				if err == nil || !slices.Equal(r.Conflicts, []string{"node:b.evidence"}) || got != edited {
					t.Fatalf("unverified annotation transferred: %v %v", r, err)
				}
			} else if err != nil || !strings.Contains(got, "Charges credit cards") || !strings.Contains(got, tc.replacement) {
				t.Fatalf("lost compatible annotation: %v %v", r, err)
			}
		})
	}
}

func TestPublicationOnBranchWithoutDefinition(t *testing.T) {
	p := project(t, true)
	dir := filepath.Join(p.root, ".laytrace")
	candidate := filepath.Join(dir, "local", "candidate.json")
	write(t, dir, "local/candidate.json", sample)
	commit := func() {
		git(t, p.root, "-c", "user.name=test", "-c", "user.email=test@example.org", "commit", "-qm", "fixture")
	}
	git(t, p.root, "add", "api.go")
	commit()
	git(t, p.root, "branch", "without-diagram")
	if _, err := p.Publish(candidate, check(t, p, candidate).Revision); err != nil {
		t.Fatal(err)
	}
	git(t, p.root, "add", ".laytrace/architecture.json", ".laytrace/.gitignore")
	commit()
	before := check(t, p, candidate)
	git(t, p.root, "switch", "-qc", "removed")
	if err := os.Remove(filepath.Join(dir, shared)); err != nil {
		t.Fatal(err)
	}
	assertDeleted := func() {
		t.Helper()
		r, err := p.Publish(candidate, check(t, p, candidate).Revision)
		if err == nil || !slices.Equal(r.Conflicts, []string{"missing-definition"}) {
			t.Fatalf("recreated deleted file: %v %v", r, err)
		}
	}
	assertDeleted()
	git(t, p.root, "add", "-u", ".laytrace/architecture.json")
	assertDeleted()
	commit()
	assertDeleted()
	git(t, p.root, "switch", "-q", "without-diagram")
	if _, err := p.Publish(candidate, before.Revision); err == nil {
		t.Fatal("accepted review from another branch")
	}
	if _, err := p.Publish(candidate, check(t, p, candidate).Revision); err != nil {
		t.Fatal(err)
	}
	if string(get(t, filepath.Join(dir, shared))) != sample || len(check(t, p, "").Reused) != 6 {
		t.Fatal("did not establish a fresh base")
	}
	if err := os.Remove(filepath.Join(dir, shared)); err != nil {
		t.Fatal(err)
	}
	assertDeleted()
}

func TestDeletionWithoutCache(t *testing.T) {
	p := project(t, true)
	dir := filepath.Join(p.root, ".laytrace")
	candidate := filepath.Join(dir, "local", "candidate.json")
	write(t, dir, shared, sample)
	git(t, p.root, "add", ".laytrace/architecture.json")
	if err := os.Rename(filepath.Join(dir, shared), candidate); err != nil {
		t.Fatal(err)
	}
	for _, stage := range []string{"unstaged", "staged"} {
		if stage == "staged" {
			git(t, p.root, "-c", "user.name=test", "-c", "user.email=test@example.org", "commit", "-qm", "fixture")
			git(t, p.root, "add", "-u", ".laytrace/architecture.json")
			write(t, dir, cache, "invalid")
		}
		r, err := p.Publish(candidate, check(t, p, candidate).Revision)
		if err == nil || !slices.Equal(r.Conflicts, []string{"missing-definition"}) {
			t.Fatalf("ignored %s deletion: %v %v", stage, r, err)
		}
	}
}

func TestReroutedConnectionRequiresLabelReview(t *testing.T) {
	p := project(t, false)
	dir := filepath.Join(p.root, ".laytrace")
	candidate := filepath.Join(dir, "local", "candidate.json")
	base := strings.Replace(sample, `"file":"event.proto"`, `"file":"event.proto","symbol":"Item"`, 1)
	write(t, dir, "local/candidate.json", base)
	if _, err := p.Publish(candidate, check(t, p, candidate).Revision); err != nil {
		t.Fatal(err)
	}
	edited := strings.Replace(base, `"label":"Item"`, `"label":"Debit account"`, 1)
	write(t, dir, shared, edited)
	write(t, dir, "local/candidate.json", strings.Replace(base, `"to":"b"`, `"to":"c"`, 1))
	r, err := p.Publish(candidate, check(t, p, candidate).Revision)
	if err == nil || !slices.Equal(r.Conflicts, []string{"connection:publish.label"}) || string(get(t, filepath.Join(dir, shared))) != edited {
		t.Fatalf("copied manual label onto a different route: %v %v", r, err)
	}
	write(t, dir, "local/candidate.json", strings.Replace(edited, `"to":"b"`, `"to":"c"`, 1))
	if _, err := p.Publish(candidate, check(t, p, candidate).Revision); err != nil {
		t.Fatal(err)
	}
}

func TestConflictingRoute(t *testing.T) {
	p := project(t, false)
	dir := filepath.Join(p.root, ".laytrace")
	candidate := filepath.Join(dir, "local", "candidate.json")
	write(t, dir, "local/candidate.json", sample)
	if _, err := p.Publish(candidate, check(t, p, candidate).Revision); err != nil {
		t.Fatal(err)
	}
	edited := strings.Replace(sample, `"to":"b"`, `"to":"c"`, 1)
	write(t, dir, shared, edited)
	r, err := p.Publish(candidate, check(t, p, candidate).Revision)
	if err == nil || !slices.Equal(r.Conflicts, []string{"connection:publish.to"}) {
		t.Fatalf("marked an unsupported endpoint verified: %v %v", r, err)
	}
	if string(get(t, filepath.Join(dir, shared))) != edited || check(t, p, "").Reason != "definition-changed" {
		t.Fatal("shared edit or unverified state lost")
	}
}

func TestNewIgnoredEvidence(t *testing.T) {
	p := project(t, true)
	write(t, p.root, ".gitignore", "event.proto\n")
	candidate := filepath.Join(p.root, ".laytrace", "local", "candidate.json")
	write(t, p.root, ".laytrace/local/candidate.json", sample)
	initial := check(t, p, "")
	if slices.Contains(initial.Changed, "event.proto") {
		t.Fatal("included undeclared ignored path")
	}
	if _, err := p.Publish(candidate, initial.Revision); err == nil {
		t.Fatal("published unreviewed evidence")
	}
	review, err := p.Check(candidate)
	if err != nil || !slices.Contains(review.Changed, "event.proto") {
		t.Fatal(review, err)
	}
	write(t, p.root, "event.proto", "new")
	if _, err := p.Publish(candidate, review.Revision); err == nil {
		t.Fatal("published modified ignored evidence")
	}
	review, err = p.Check(candidate)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Publish(candidate, review.Revision); err != nil {
		t.Fatal(err)
	}
	if r := check(t, p, ""); len(r.Reused) != 6 {
		t.Fatal(r)
	}
	write(t, p.root, "event.proto", "updated")
	if r := check(t, p, ""); !slices.Equal(r.Reused, []string{"node:c"}) {
		t.Fatal(r)
	}
}

func TestLargeMergedDefinition(t *testing.T) {
	var s snapshot
	if _, conflicts := s.merge([]byte(sample)); len(conflicts) != 0 {
		t.Fatal(conflicts)
	}
	s.old = s.current
	s.old.Version = 1
	s.raw = []byte(strings.Replace(sample, "Consumer", "Manual name", 1))
	// Indentation alone would push this compact definition over the byte limit.
	ids := strings.Repeat(`"id",`, 100000) + `"last"`
	draft := strings.Replace(sample, `"id":"a"`, `"id":"a","identifiers":[`+ids+`]`, 1)
	got, conflicts := s.merge([]byte(draft))
	if len(conflicts) != 0 || len(got) > diagram.MaxBytes || !bytes.Contains(got, []byte("Manual name")) || !bytes.Contains(got, []byte(ids)) {
		t.Fatal(len(got), conflicts)
	}
}

func TestPublication(t *testing.T) {
	p := project(t, true)
	dir := filepath.Join(p.root, ".laytrace")
	path := filepath.Join(dir, shared)
	candidate := filepath.Join(dir, "local", "candidate.json")
	publish := func(doc string, wantConflict bool) {
		t.Helper()
		write(t, dir, "local/candidate.json", doc)
		review := check(t, p, candidate)
		r, err := p.Publish(candidate, review.Revision)
		if (err != nil) != wantConflict || wantConflict && len(r.Conflicts) == 0 {
			t.Fatal(review, r, err)
		}
	}
	publish(sample, false)
	if got := check(t, p, ""); len(got.Reused) != 6 {
		t.Fatal(got)
	}
	override := strings.Replace(sample, "Consumer", "Curated name", 1)
	write(t, dir, shared, override)
	publish(sample, false)
	publish(sample, false)
	if string(get(t, path)) != override {
		t.Fatal("manual name lost")
	}
	publish(strings.Replace(sample, "Consumer", "Conflicting edit", 1), true)
	if string(get(t, path)) != override {
		t.Fatal("conflict overwrote manual work")
	}
	before := check(t, p, candidate)
	write(t, p.root, "consumer.go", "xyz")
	if _, err := p.Publish(candidate, before.Revision); err == nil {
		t.Fatal("accepted stale source")
	}
	before = check(t, p, candidate)
	write(t, dir, shared, override+"\n")
	if _, err := p.Publish(candidate, before.Revision); err == nil {
		t.Fatal("accepted stale definition")
	}
	write(t, p.root, "consumer.go", "abc")
	if err := os.Rename(filepath.Join(p.root, "consumer.go"), filepath.Join(p.root, "worker.go")); err != nil {
		t.Fatal(err)
	}
	moved := strings.Replace(sample, "consumer.go", "worker.go", 1)
	publish(moved, false)
	if !bytes.Contains(get(t, path), []byte("Curated name")) {
		t.Fatal("lost override on move")
	}
	prev := filepath.Join(dir, "local", "previous-"+digest([]byte(override+"\n"))+".json")
	if string(get(t, prev)) != override+"\n" {
		t.Fatal("missing recovery copy")
	}
	write(t, p.root, "replacement.go", "another resource")
	publish(strings.Replace(sample, "consumer.go", "replacement.go", 1), true)
	saved := get(t, path)
	write(t, dir, cache, "invalid")
	publish(moved, true)
	if !bytes.Equal(saved, get(t, path)) {
		t.Fatal("replaced without base")
	}
	publish(string(saved), false)
	write(t, dir, shared, "invalid")
	if _, err := p.Publish(candidate, "invalid"); err == nil || string(get(t, path)) != "invalid" {
		t.Fatal("overwrote corrupt file")
	}

	clone := project(t, false)
	write(t, clone.root, "worker.go", "abc")
	write(t, clone.root, ".laytrace/"+shared, string(saved))
	r := check(t, clone, candidate)
	if r.Reason != "missing-or-invalid-cache" {
		t.Fatal(r)
	}
	if _, err := clone.Publish(candidate, r.Revision); err != nil {
		t.Fatal(err)
	}
	if got := check(t, clone, ""); len(got.Reused) != 6 {
		t.Fatal(got)
	}
}

func TestConcurrentPublish(t *testing.T) {
	p := project(t, false)
	revisions := map[string]string{}
	dir := t.TempDir()
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for _, name := range []string{"left", "right"} {
		write(t, dir, name, strings.Replace(sample, "Consumer", name, 1))
		path := filepath.Join(dir, name)
		revisions[path] = check(t, p, path).Revision
	}
	for path, revision := range revisions {
		wg.Go(func() { _, err := p.Publish(path, revision); results <- err })
	}
	wg.Wait()
	if (<-results == nil) == (<-results == nil) {
		t.Fatal("expected exactly one successful writer")
	}
}

func TestUnsafeCandidateAndCacheFailure(t *testing.T) {
	p := project(t, false)
	dir := filepath.Join(p.root, ".laytrace")
	input := t.TempDir()
	source := filepath.Join(input, "candidate")
	write(t, input, "candidate", strings.Replace(sample, "API", "password=CANARY_NOT_FOR_OUTPUT", 1))
	if _, err := p.Publish(source, check(t, p, "").Revision); err == nil || strings.Contains(err.Error(), "CANARY") {
		t.Fatal("unsafe publication or diagnostic")
	}
	if _, err := os.Stat(filepath.Join(dir, shared)); !os.IsNotExist(err) {
		t.Fatal("wrote rejected input")
	}
	write(t, input, "candidate", sample)
	write(t, p.root, "api.go", "password=CANARY_NOT_FOR_OUTPUT")
	if err := os.Mkdir(filepath.Join(dir, cache), 0700); err != nil {
		t.Fatal(err)
	}
	result, err := p.Publish(source, check(t, p, source).Revision)
	if err != nil || result.Warning == "" {
		t.Fatal(result, err)
	}
	if got := check(t, p, ""); got.Reason != "missing-or-invalid-cache" {
		t.Fatal(got)
	}
	if bytes.Contains(get(t, filepath.Join(dir, shared)), []byte("CANARY")) {
		t.Fatal("copied source text")
	}
}

func TestBackupAndDeletedEvidence(t *testing.T) {
	p := project(t, false)
	dir := filepath.Join(p.root, ".laytrace")
	path := filepath.Join(dir, shared)
	candidate := filepath.Join(dir, "local", "candidate.json")
	write(t, dir, "local/candidate.json", sample)
	if _, err := p.Publish(candidate, check(t, p, candidate).Revision); err != nil {
		t.Fatal(err)
	}
	before := get(t, path)
	blocked := filepath.Join(dir, "local", "previous-"+digest(before)+".json")
	if err := os.Mkdir(blocked, 0700); err != nil {
		t.Fatal(err)
	}
	write(t, dir, "local/candidate.json", strings.Replace(sample, "Consumer", "Worker", 1))
	if _, err := p.Publish(candidate, check(t, p, candidate).Revision); err == nil || !bytes.Equal(before, get(t, path)) {
		t.Fatal("replaced without recovery copy")
	}
	if err := os.Remove(blocked); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(p.root, "event.proto")); err != nil {
		t.Fatal(err)
	}
	r := check(t, p, candidate)
	if !slices.Contains(r.Affected, "connection:publish") {
		t.Fatal(r)
	}
	if _, err := p.Publish(candidate, r.Revision); err == nil {
		t.Fatal("accepted stale relationship")
	}
	replacement := `{"schemaVersion":2,"title":"Test","defaultView":"view:app","nodes":[{"id":"c","name":"Isolated","evidence":[{"file":"isolated.go","basis":"observed"}]}],"connections":[],"views":[{"id":"app","kind":"application","name":"Application","nodes":["c"],"connections":[]}],"workflows":[]}`
	write(t, dir, "local/candidate.json", replacement)
	if _, err := p.Publish(candidate, check(t, p, candidate).Revision); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(get(t, path), []byte("publish")) {
		t.Fatal("retained obsolete operation")
	}
}
