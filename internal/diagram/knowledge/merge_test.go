package knowledge

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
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
	if snap.sameIdentity(record{"identifiers": []any{"primary-db"}}, record{"identifiers": []any{"primary-db-copy"}}) {
		t.Fatal("distinct storage reused an ID")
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
		review := check(t, p)
		r, err := p.Publish(candidate, review.Revision)
		if (err != nil) != wantConflict || wantConflict && len(r.Conflicts) == 0 {
			t.Fatal(review, r, err)
		}
	}
	publish(sample, false)
	if got := check(t, p); len(got.Reused) != 6 {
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
	before := check(t, p)
	write(t, p.root, "consumer.go", "xyz")
	if _, err := p.Publish(candidate, before.Revision); err == nil {
		t.Fatal("accepted stale source")
	}
	before = check(t, p)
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
	r := check(t, clone)
	if r.Reason != "missing-or-invalid-cache" {
		t.Fatal(r)
	}
	if _, err := clone.Publish(candidate, r.Revision); err != nil {
		t.Fatal(err)
	}
	if got := check(t, clone); len(got.Reused) != 6 {
		t.Fatal(got)
	}
}

func TestConcurrentPublish(t *testing.T) {
	p := project(t, false)
	revision := check(t, p).Revision
	dir := t.TempDir()
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for _, name := range []string{"left", "right"} {
		write(t, dir, name, strings.Replace(sample, "Consumer", name, 1))
		wg.Go(func() { _, err := p.Publish(filepath.Join(dir, name), revision); results <- err })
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
	if _, err := p.Publish(source, check(t, p).Revision); err == nil || strings.Contains(err.Error(), "CANARY") {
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
	result, err := p.Publish(source, check(t, p).Revision)
	if err != nil || result.Warning == "" {
		t.Fatal(result, err)
	}
	if got := check(t, p); got.Reason != "missing-or-invalid-cache" {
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
	if _, err := p.Publish(candidate, check(t, p).Revision); err != nil {
		t.Fatal(err)
	}
	before := get(t, path)
	blocked := filepath.Join(dir, "local", "previous-"+digest(before)+".json")
	if err := os.Mkdir(blocked, 0700); err != nil {
		t.Fatal(err)
	}
	write(t, dir, "local/candidate.json", strings.Replace(sample, "Consumer", "Worker", 1))
	if _, err := p.Publish(candidate, check(t, p).Revision); err == nil || !bytes.Equal(before, get(t, path)) {
		t.Fatal("replaced without recovery copy")
	}
	if err := os.Remove(blocked); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(p.root, "event.proto")); err != nil {
		t.Fatal(err)
	}
	r := check(t, p)
	if !slices.Contains(r.Affected, "connection:publish") {
		t.Fatal(r)
	}
	if _, err := p.Publish(candidate, r.Revision); err == nil {
		t.Fatal("accepted stale relationship")
	}
	replacement := `{"schemaVersion":2,"title":"Test","defaultView":"view:app","nodes":[{"id":"c","name":"Isolated","evidence":[{"file":"isolated.go","basis":"observed"}]}],"connections":[],"views":[{"id":"app","kind":"application","name":"Application","nodes":["c"],"connections":[]}],"workflows":[]}`
	write(t, dir, "local/candidate.json", replacement)
	if _, err := p.Publish(candidate, r.Revision); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(get(t, path), []byte("publish")) {
		t.Fatal("retained obsolete operation")
	}
}
