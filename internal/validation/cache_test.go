package validation

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
)

// Tests for the binding-keyed compiled-schema cache: the registry digest and
// generation kept with the registry, one entry per caller identity replaced in
// place, and no registry body read on a hit (0028 MADR rows K4, K9, K10, K12,
// K21, K22).

const cacheBase = "https://fixture.invalid/base"

func refDoc(uri string) map[string]any { return map[string]any{"$ref": uri} }

func registerOK(t *testing.T, a *Adapter, uri string, doc any) {
	t.Helper()
	if err := a.Register(uri, doc); err != nil {
		t.Fatalf("FAIL register %s: %v", uri, err)
	}
}

func compileRef(t *testing.T, a *Adapter, identity string) *Compiled {
	t.Helper()
	compiled, err := a.Compile(identity, "https://fixture.invalid/"+identity, refDoc(cacheBase))
	if err != nil {
		t.Fatalf("FAIL compile %s: %v", identity, err)
	}
	return compiled
}

// checkString reports whether compiled still behaves as the base resource's
// string schema: a string passes and a number fails.
func checkString(t *testing.T, label string, compiled *Compiled) {
	t.Helper()
	if compiled.Validate("x") != nil || compiled.Validate(json.Number("1")) == nil {
		t.Errorf("FAIL %s: compiled schema no longer validates as the string schema it was built from", label)
	}
}

// K4: a Compile hit hashes only the profile, canonical URI, body and the stored
// registry digest. Before each call every registered body is replaced with
// different bytes, so a hit that reads any registry body computes another key
// and misses; the count of such misses is the count of registry-body reads on
// a hit.
func TestCompileHitReadsNoRegistryBody(t *testing.T) {
	const calls = 20
	a := New(64)
	registerOK(t, a, cacheBase, map[string]any{"type": "string"})
	registerOK(t, a, "https://fixture.invalid/other", map[string]any{"type": "integer"})
	first := compileRef(t, a, "probe")
	reads := 0
	for call := range calls {
		a.mu.Lock()
		for uri, entry := range a.resources {
			entry.body = append([]byte(fmt.Sprintf("read-on-hit-%d:", call)), entry.body...)
			a.resources[uri] = entry
		}
		a.mu.Unlock()
		if compileRef(t, a, "probe") != first {
			reads++
		}
	}
	if reads != 0 {
		t.Errorf("FAIL compile hit read a registry body: %d of %d hits recomputed the key from registry bodies", reads, calls)
	}
	if hits := a.CompileHits("probe"); hits != calls-reads {
		t.Errorf("FAIL compile hits recorded %d, want %d", hits, calls-reads)
	}
	checkString(t, "probe", first)
}

// K12, K21: one entry per caller identity, replaced in place when the registry
// or the content changes; maxCache counts identities, so a replacement in a
// full cache succeeds and only a new identity is refused.
func TestCompiledCacheReplaceInPlace(t *testing.T) {
	t.Run("late-registrations", func(t *testing.T) {
		const late = 8
		identities := []string{"alpha", "beta", "gamma"}
		a := New(64)
		registerOK(t, a, cacheBase, map[string]any{"type": "string"})
		if got := a.Generation(); got != 1 {
			t.Errorf("FAIL generation after the first registration is %d, want 1", got)
		}
		previous := map[string]*Compiled{}
		for _, identity := range identities {
			previous[identity] = compileRef(t, a, identity)
		}
		for round := 1; round <= late; round++ {
			registerOK(t, a, fmt.Sprintf("https://fixture.invalid/late-%d", round), true)
			if got, want := a.Generation(), uint64(round+1); got != want {
				t.Errorf("FAIL generation after late registration %d is %d, want %d", round, got, want)
			}
			for _, identity := range identities {
				current := compileRef(t, a, identity)
				if current == previous[identity] {
					t.Errorf("FAIL %s reused an entry compiled under an older registry after late registration %d", identity, round)
				}
				checkString(t, identity, current)
				previous[identity] = current
			}
			if got := a.Entries(); got != len(identities) {
				t.Errorf("FAIL after late registration %d the compiled map holds %d entries, want %d (one per identity)", round, got, len(identities))
			}
		}
		for _, identity := range identities {
			if compileRef(t, a, identity) != previous[identity] {
				t.Errorf("FAIL %s missed after the registry settled", identity)
			}
		}
	})
	t.Run("changed-content", func(t *testing.T) {
		a := New(4)
		compileOK(t, a, "reused", `{"type":"string"}`)
		compileOK(t, a, "reused", `{"type":"integer"}`)
		compileOK(t, a, "reused", `{"type":"boolean"}`)
		if got := a.Entries(); got != 1 {
			t.Errorf("FAIL changed content under one identity holds %d entries, want 1", got)
		}
	})
	t.Run("full-cache-replacement", func(t *testing.T) {
		a := New(2)
		registerOK(t, a, cacheBase, map[string]any{"type": "string"})
		compileRef(t, a, "alpha")
		compileRef(t, a, "beta")
		registerOK(t, a, "https://fixture.invalid/late", true)
		replaced, err := a.Compile("alpha", "https://fixture.invalid/alpha", refDoc(cacheBase))
		if err != nil {
			t.Errorf("FAIL replacement refused in a full cache: %v", err)
		} else {
			checkString(t, "alpha replacement", replaced)
		}
		if got := a.Entries(); got != 2 {
			t.Errorf("FAIL full cache holds %d entries after a replacement, want 2", got)
		}
		_, err = a.Compile("gamma", "https://fixture.invalid/gamma", refDoc(cacheBase))
		if err == nil || !strings.Contains(err.Error(), "cache full") {
			t.Errorf("FAIL new identity in a full cache: want a cache-full refusal, got %v", err)
		}
	})
}

// K21: a caller holding a replaced *Compiled keeps a working schema; the
// replacement never writes through the old handle.
func TestReplacedEntryStaysUsable(t *testing.T) {
	a := New(8)
	old := compileOK(t, a, "held", `{"type":"string"}`)
	replacement := compileOK(t, a, "held", `{"type":"integer"}`)
	if old == replacement {
		t.Error("FAIL changed content returned the held handle")
	}
	checkString(t, "held handle after a content replacement", old)
	if replacement.Validate(json.Number("1")) != nil || replacement.Validate("x") == nil {
		t.Error("FAIL replacement does not validate as the integer schema")
	}
	registerOK(t, a, "https://fixture.invalid/late", true)
	again := compileOK(t, a, "held", `{"type":"integer"}`)
	if again == replacement {
		t.Error("FAIL registry change returned the held handle")
	}
	checkString(t, "first handle after a registry replacement", old)
	for label, handle := range map[string]*Compiled{"held replacement": replacement, "current": again} {
		if handle.Validate(json.Number("1")) != nil || handle.Validate("x") == nil {
			t.Errorf("FAIL %s handle no longer validates as the integer schema", label)
		}
	}
}

// K9: compiles from several goroutines while another registers resources. Every
// result is a working schema, and once the registry settles each identity hits.
func TestConcurrentCompileDuringRegistration(t *testing.T) {
	const (
		workers       = 8
		identities    = 4
		rounds        = 25
		registrations = 16
	)
	a := New(256)
	registerOK(t, a, cacheBase, map[string]any{"type": "string"})
	start := make(chan struct{})
	var wait sync.WaitGroup
	wait.Go(func() {
		<-start
		for index := range registrations {
			if err := a.Register(fmt.Sprintf("https://fixture.invalid/late-%d", index), true); err != nil {
				t.Errorf("FAIL concurrent registration %d: %v", index, err)
			}
		}
	})
	for worker := range workers {
		wait.Go(func() {
			<-start
			identity := fmt.Sprintf("worker-%d", worker%identities)
			for round := range rounds {
				compiled, err := a.Compile(identity, "https://fixture.invalid/"+identity, refDoc(cacheBase))
				if err != nil {
					t.Errorf("FAIL %s round %d: %v", identity, round, err)
					continue
				}
				checkString(t, identity, compiled)
				_ = a.Generation()
			}
		})
	}
	close(start)
	wait.Wait()
	for index := range identities {
		identity := fmt.Sprintf("worker-%d", index)
		settled := compileRef(t, a, identity)
		if compileRef(t, a, identity) != settled {
			t.Errorf("FAIL %s missed twice after the registry settled", identity)
		}
		checkString(t, identity, settled)
	}
}

// K10: two identities with byte-identical schemas keep two entries; no
// cross-identity de-duplication.
func TestIdenticalBodiesKeepTwoIdentities(t *testing.T) {
	a := New(8)
	const canonical = "https://fixture.invalid/shared-body"
	compile := func(identity string) *Compiled {
		compiled, err := a.Compile(identity, canonical, map[string]any{"type": "string"})
		if err != nil {
			t.Fatalf("FAIL compile %s: %v", identity, err)
		}
		return compiled
	}
	first, second := compile("first"), compile("second")
	if first == second {
		t.Error("FAIL two identities with one body share a compiled entry")
	}
	if got := a.Entries(); got != 2 {
		t.Errorf("FAIL two identities hold %d entries, want 2", got)
	}
	if compile("first") != first || compile("second") != second {
		t.Error("FAIL an identity's hit returned another identity's entry")
	}
	for _, identity := range []string{"first", "second"} {
		if got := a.CompileHits(identity); got != 1 {
			t.Errorf("FAIL %s recorded %d hits, want 1", identity, got)
		}
	}
	checkString(t, "first", first)
	checkString(t, "second", second)
}
