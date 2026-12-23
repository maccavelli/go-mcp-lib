package protocol

import (
	"crypto/sha256"
	"fmt"
	"sync"
	"testing"

	"github.com/maccavelli/go-mcp-lib/internal/validation"
)

// Tests for the generation-checked per-pointer memo in the generated validateBinding (0028 MADR rows K4, K6, K7,
// K9, K12 to K15, K20, K21). Each test builds its own adapter with newProtocolAdapter and its own memo, so a
// first call is a true miss whatever other tests did to the package's shared state.

const (
	memoPointer = "#/$defs/TextContent"
	memoValid   = `{"type":"text","text":"hello"}`
	memoInvalid = `{"type":"text","text":5}`
)

// memoPointers are the bindings the replacement and concurrency tests drive.
var memoPointers = []string{"#/$defs/TextContent", "#/$defs/ImageContent", "#/$defs/ResourceLink"}

// newTestMemo returns a fresh protocol adapter, an empty memo and a validate function over both.
func newTestMemo(t *testing.T) (*validation.Adapter, *bindingMemo, func(pointer, body string) error) {
	t.Helper()
	adapter, err := newProtocolAdapter()
	if err != nil {
		t.Fatalf("FAIL newProtocolAdapter: %v", err)
	}
	memo := &bindingMemo{}
	return adapter, memo, func(pointer, body string) error { return memo.validate(adapter, pointer, []byte(body)) }
}

func bindingIdentity(pointer string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(pointer))) }

func memoSize(memo *bindingMemo) int {
	n := 0
	memo.entries.Range(func(any, any) bool { n++; return true })
	return n
}

func registerExtra(t *testing.T, adapter *validation.Adapter, uri string) {
	t.Helper()
	if err := adapter.Register(uri, map[string]any{"type": "string"}); err != nil {
		t.Fatalf("FAIL register %s: %v", uri, err)
	}
}

// K4: after the first compile, repeated messages on one pointer are memo hits that never reach Compile, so the
// adapter records no Compile hit for the identity.
func TestMemoHitSkipsCompile(t *testing.T) {
	adapter, memo, validate := newTestMemo(t)
	for call := 1; call <= 6; call++ {
		if err := validate(memoPointer, memoValid); err != nil {
			t.Fatalf("FAIL call %d: valid body refused: %v", call, err)
		}
	}
	if hits := adapter.CompileHits(bindingIdentity(memoPointer)); hits != 0 {
		t.Errorf("FAIL memo hit called Compile: %d Compile hits after 5 repeated messages, want 0", hits)
	}
	if entries := adapter.Entries(); entries != 1 {
		t.Errorf("FAIL compiled map holds %d entries, want 1", entries)
	}
	if size := memoSize(memo); size != 1 {
		t.Errorf("FAIL memo holds %d entries, want 1", size)
	}
}

// K6: a resource registered after a compile bumps the adapter's generation; the memo entry from before is not
// used again, and the replacement carries the new generation.
func TestMemoMissAfterRegistration(t *testing.T) {
	adapter, memo, validate := newTestMemo(t)
	if err := validate(memoPointer, memoValid); err != nil {
		t.Fatalf("FAIL first call: %v", err)
	}
	_, first, ok := memo.load(memoPointer)
	if !ok {
		t.Fatal("FAIL no memo entry after the first call")
	}
	registerExtra(t, adapter, "https://schema.invalid/late.json")
	if err := validate(memoPointer, memoValid); err != nil {
		t.Fatalf("FAIL call after registration: %v", err)
	}
	generation, second, ok := memo.load(memoPointer)
	switch {
	case !ok:
		t.Error("FAIL no memo entry after the registration")
	case second == first:
		t.Error("FAIL memo reused the compilation from before the registration")
	case generation != adapter.Generation():
		t.Errorf("FAIL memo entry generation %d, adapter generation %d", generation, adapter.Generation())
	}
	if err := validate(memoPointer, memoInvalid); err == nil {
		t.Error("FAIL invalid body accepted after the registration")
	}
}

// K7: driving bindings registers nothing on the protocol adapter; its generation stays at its set-up value, both
// on a fresh adapter and on the package's shared one behind validateBinding.
func TestProtocolAdapterRegistryFixed(t *testing.T) {
	adapter, _, validate := newTestMemo(t)
	setUp := adapter.Generation()
	for _, pointer := range memoPointers {
		_ = validate(pointer, memoValid)
	}
	if got := adapter.Generation(); got != setUp {
		t.Errorf("FAIL fresh adapter: generation %d after driving bindings, %d after set-up", got, setUp)
	}
	for _, pointer := range memoPointers {
		_ = validateBinding(pointer, []byte(memoValid))
	}
	if schemaState.err != nil {
		t.Fatalf("FAIL shared adapter set-up: %v", schemaState.err)
	}
	if got := schemaState.adapter.Generation(); got != setUp {
		t.Errorf("FAIL shared adapter: generation %d after driving bindings, want the set-up value %d", got, setUp)
	}
}

// K13: the same invalid instance gives the same error on the first call and on a memo hit.
func TestValidationErrorStableOnMemoHit(t *testing.T) {
	_, _, validate := newTestMemo(t)
	for _, c := range validationGoldenCases {
		first := validate(c.pointer, c.body)
		second := validate(c.pointer, c.body)
		switch {
		case first == nil || second == nil:
			t.Errorf("FAIL %s: first error %v, second error %v; both must be non-nil", c.name, first, second)
		case first.Error() != second.Error():
			t.Errorf("FAIL %s: error changed on the memo hit\nfirst:  %s\nsecond: %s", c.name, first, second)
		}
	}
}

// K14: a compile failure is returned on every call and never stored.
func TestCompileFailureNotMemoised(t *testing.T) {
	_, memo, validate := newTestMemo(t)
	const unknown = "#/$defs/NoSuchDefinition"
	for call := 1; call <= 2; call++ {
		if err := validate(unknown, memoValid); err == nil {
			t.Errorf("FAIL call %d: unknown pointer compiled", call)
		}
	}
	if size := memoSize(memo); size != 0 {
		t.Errorf("FAIL memo holds %d entries after two compile failures, want 0", size)
	}
}

// K15: building the adapter compiles nothing; one use compiles one binding.
func TestNoEagerCompile(t *testing.T) {
	adapter, _, validate := newTestMemo(t)
	if entries := adapter.Entries(); entries != 0 {
		t.Errorf("FAIL a new adapter holds %d compiled entries, want 0", entries)
	}
	if err := validate(memoPointer, memoValid); err != nil {
		t.Fatalf("FAIL one use: %v", err)
	}
	if entries := adapter.Entries(); entries != 1 {
		t.Errorf("FAIL one use left %d compiled entries, want 1", entries)
	}
}

// K12: driving every generated binding, each with two different bodies, leaves one memo entry and one compiled
// entry per distinct pointer, never more than len(SchemaBindings()).
func TestMemoBoundedByBindings(t *testing.T) {
	bindings, err := SchemaBindings()
	if err != nil {
		t.Fatalf("FAIL SchemaBindings: %v", err)
	}
	distinct := make(map[string]bool)
	for _, binding := range bindings {
		distinct[binding.Pointer] = true
	}
	adapter, memo, validate := newTestMemo(t)
	for _, body := range []string{`null`, `{"probe":1}`} {
		for pointer := range distinct {
			_ = validate(pointer, body)
		}
	}
	if size := memoSize(memo); size != len(distinct) || size > len(bindings) {
		t.Errorf("FAIL memo holds %d entries, want %d (one per distinct pointer, at most %d)", size, len(distinct), len(bindings))
	}
	if entries := adapter.Entries(); entries != len(distinct) {
		t.Errorf("FAIL compiled map holds %d entries, want %d", entries, len(distinct))
	}
}

// K20: the memo reads the generation before Compile and stores that value. A registration between the read and
// Compile leaves an entry older than the adapter, so the next call compiles again.
func TestMemoGenerationReadBeforeCompile(t *testing.T) {
	adapter, memo, validate := newTestMemo(t)
	hooked := false
	memoAfterGenerationRead = func() {
		if !hooked {
			hooked = true
			registerExtra(t, adapter, "https://schema.invalid/hooked.json")
		}
	}
	t.Cleanup(func() { memoAfterGenerationRead = nil })
	before := adapter.Generation()
	if err := validate(memoPointer, memoValid); err != nil {
		t.Fatalf("FAIL first call: %v", err)
	}
	if !hooked || adapter.Generation() != before+1 {
		t.Fatalf("FAIL the hook did not register between the read and Compile: hooked=%v generation %d", hooked, adapter.Generation())
	}
	generation, _, ok := memo.load(memoPointer)
	if !ok {
		t.Fatal("FAIL no memo entry after the first call")
	}
	if generation != before {
		t.Errorf("FAIL stored generation %d, want %d (read before Compile); the entry looks fresher than its registry", generation, before)
	}
	if err := validate(memoPointer, memoValid); err != nil {
		t.Fatalf("FAIL second call: %v", err)
	}
	if generation, _, _ := memo.load(memoPointer); generation != adapter.Generation() {
		t.Errorf("FAIL the next call did not compile again: stored generation %d, adapter generation %d", generation, adapter.Generation())
	}
}

// K21: after each of N late registrations, every pointer is driven again. The compiled map keeps one entry per
// identity and the memo one per pointer, each replaced in place at the adapter's current generation.
func TestCompiledCacheReplaceInPlace(t *testing.T) {
	const late = 8
	adapter, memo, validate := newTestMemo(t)
	drive := func(round int) {
		for _, pointer := range memoPointers {
			if err := validate(pointer, memoInvalid); err == nil {
				t.Errorf("FAIL round %d %s: invalid body accepted", round, pointer)
			}
		}
		if entries := adapter.Entries(); entries != len(memoPointers) {
			t.Errorf("FAIL round %d: compiled map holds %d entries, want %d", round, entries, len(memoPointers))
		}
		if size := memoSize(memo); size != len(memoPointers) {
			t.Errorf("FAIL round %d: memo holds %d entries, want %d", round, size, len(memoPointers))
		}
		for _, pointer := range memoPointers {
			if generation, _, ok := memo.load(pointer); !ok || generation != adapter.Generation() {
				t.Errorf("FAIL round %d %s: memo entry present=%v generation %d, adapter generation %d", round, pointer, ok, generation, adapter.Generation())
			}
		}
	}
	drive(0)
	for round := 1; round <= late; round++ {
		registerExtra(t, adapter, fmt.Sprintf("https://schema.invalid/late/%d.json", round))
		drive(round)
	}
}

// K9: goroutines validate through one memo while another registers resources. Every call keeps its result, and
// once registration stops each pointer's next call leaves an entry at the adapter's generation. Run under -race.
func TestMemoConcurrentDuringRegistration(t *testing.T) {
	const workers, rounds, registrations = 6, 20, 4
	adapter, memo, validate := newTestMemo(t)
	pointers := memoPointers[:2]
	var wg sync.WaitGroup
	failures := make(chan string, workers*rounds*len(pointers)*2+registrations)
	for worker := range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for round := range rounds {
				for _, pointer := range pointers {
					if err := validate(pointer, memoInvalid); err == nil {
						failures <- fmt.Sprintf("FAIL worker %d round %d %s: invalid body accepted", worker, round, pointer)
					}
				}
				if err := validate(memoPointer, memoValid); err != nil {
					failures <- fmt.Sprintf("FAIL worker %d round %d: valid body refused: %v", worker, round, err)
				}
			}
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := range registrations {
			if err := adapter.Register(fmt.Sprintf("https://schema.invalid/concurrent/%d.json", i), map[string]any{"type": "string"}); err != nil {
				failures <- fmt.Sprintf("FAIL register %d: %v", i, err)
			}
		}
	}()
	wg.Wait()
	close(failures)
	for failure := range failures {
		t.Error(failure)
	}
	for _, pointer := range pointers {
		if err := validate(pointer, memoInvalid); err == nil {
			t.Errorf("FAIL %s after registration: invalid body accepted", pointer)
		}
		if generation, _, ok := memo.load(pointer); !ok || generation != adapter.Generation() {
			t.Errorf("FAIL %s: memo entry present=%v generation %d after registration stopped, adapter generation %d", pointer, ok, generation, adapter.Generation())
		}
	}
	if entries := adapter.Entries(); entries != len(pointers) {
		t.Errorf("FAIL compiled map holds %d entries, want %d", entries, len(pointers))
	}
}
