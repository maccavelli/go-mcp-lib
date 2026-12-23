// Package validation owns the bounded Draft 2020-12 validation profile. Schema
// snapshots and exact numeric projections are immutable; references resolve
// exclusively from the local registry. SDK validation is a separate boundary.
package validation

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"sync"
	"sync/atomic"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

type resource struct {
	document any
	body     []byte
	protocol bool
}

// Adapter retains immutable registered documents and one compilation per
// caller identity. The registry's digest and generation change with the
// registry, under the mutex; each compilation stores its content key and the
// generation and digest it was compiled under, and a mismatch replaces it in
// place. The mutex serializes publication, including concurrent first
// compilations; the generation is also readable without it.
type Adapter struct {
	mu         sync.Mutex
	resources  map[string]resource
	digest     [sha256.Size]byte
	generation atomic.Uint64
	compiled   map[string]compiledEntry
	hits       map[string]int
	maxCache   int
}

// compiledEntry is one identity's compilation and the registry it was compiled
// against. key covers the profile, canonical URI, schema bytes and digest.
type compiledEntry struct {
	key        [sha256.Size]byte
	generation uint64
	digest     [sha256.Size]byte
	compiled   *Compiled
}

// New creates bounded registry and compilation caches; nonpositive uses 256.
func New(maxCache int) *Adapter {
	if maxCache <= 0 {
		maxCache = 256
	}
	a := &Adapter{resources: make(map[string]resource), compiled: make(map[string]compiledEntry),
		hits: make(map[string]int), maxCache: maxCache}
	a.digest = registryDigest(a.resources)
	return a
}

func snapshot(document any) (resource, error) {
	body, err := json.Marshal(document)
	if err != nil {
		return resource{}, fmt.Errorf("validation: snapshot: %w", err)
	}
	var owned any
	if err := exactUnmarshal(string(body), &owned); err != nil {
		return resource{}, fmt.Errorf("validation: snapshot: %w", err)
	}
	return resource{document: owned, body: body}, nil
}

// Register snapshots a document before retaining it under its canonical URI.
func (a *Adapter) Register(canonical string, doc any) error {
	owned, err := snapshot(doc)
	if err != nil {
		return err
	}
	return a.register(canonical, owned)
}

func (a *Adapter) register(canonical string, owned resource) error {
	if err := CheckURI(canonical); err != nil {
		return fmt.Errorf("validation: canonical resource URI: %w", err)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if _, exists := a.resources[canonical]; exists {
		return fmt.Errorf("validation: duplicate canonical URI %s", canonical)
	}
	if len(a.resources) >= a.maxCache {
		return fmt.Errorf("validation: resource registry full (%d entries)", a.maxCache)
	}
	a.resources[canonical] = owned
	a.digest = registryDigest(a.resources)
	a.generation.Add(1)
	return nil
}

// Generation counts successful registrations. It is an atomic load and takes
// no lock; a compilation stores the generation it was compiled under.
func (a *Adapter) Generation() uint64 {
	return a.generation.Load()
}

// CompileHits reports how many Compile calls for identity reused its entry.
func (a *Adapter) CompileHits(identity string) int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.hits[identity]
}

// Entries reports the number of cached compilations, one per caller identity.
func (a *Adapter) Entries() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.compiled)
}

// Compile snapshots a schema and caches one compilation per caller identity.
// The entry's content key binds the fixed profile version, canonical URI,
// schema bytes and the registry digest; it also stores the registry generation.
// Changed content, or a registration since, compiles again and replaces the
// identity's entry in place, so changed content under a reused caller identity
// cannot reuse a stale schema. A replaced *Compiled is never written to: a
// caller holding it keeps a working schema. The bound counts identities.
func (a *Adapter) Compile(identity, canonical string, doc any) (*Compiled, error) {
	owned, err := snapshot(doc)
	if err != nil {
		return nil, err
	}
	if err := CheckURI(canonical); err != nil {
		return nil, fmt.Errorf("validation: canonical schema URI: %w", err)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	key := a.cacheKey(canonical, owned.body)
	generation := a.generation.Load()
	cached, exists := a.compiled[identity]
	if exists && cached.key == key && cached.generation == generation && cached.digest == a.digest {
		a.hits[identity]++
		return cached.compiled, nil
	}
	if !exists && len(a.compiled) >= a.maxCache {
		return nil, fmt.Errorf("validation: compilation cache full (%d entries); raise the bound deliberately, not silently", a.maxCache)
	}
	if err := checkProfile(owned.document, canonical); err != nil {
		return nil, err
	}
	compiler := jsonschema.NewCompiler()
	compiler.DefaultDraft(jsonschema.Draft2020)
	compiler.UseLoader(registryLoader(a.resources))
	compiler.UseRegexpEngine(compilePattern)
	installProtocolRules(compiler, a.resources)
	if err := compiler.AddResource(canonical, owned.document); err != nil {
		return nil, fmt.Errorf("validation: compile %s: %w", identity, shortErr(err))
	}
	schema, err := compiler.Compile(canonical)
	if err != nil {
		return nil, fmt.Errorf("validation: compile %s: %w", identity, shortErr(err))
	}
	wrapped, err := wrapCompiled(schema)
	if err != nil {
		return nil, err
	}
	// Replace in place: the map entry changes, the old *Compiled does not.
	a.compiled[identity] = compiledEntry{key: key, generation: generation, digest: a.digest, compiled: wrapped}
	// Bound this diagnostic map by the same successful compilation population.
	if _, ok := a.hits[identity]; !ok {
		a.hits[identity] = 0
	}
	return wrapped, nil
}

// cacheKey hashes the content of one compilation request with the registry
// digest kept with the registry. It reads no registered body. Call with a.mu.
func (a *Adapter) cacheKey(canonical string, body []byte) [sha256.Size]byte {
	// JSON encoding length-delimits every component, including caller strings.
	return hashTuple([]any{"draft2020-exact-local-protocol-v1", canonical, string(body), hex.EncodeToString(a.digest[:])})
}

// registryDigest hashes every registered resource's URI, body and protocol
// flag in URI order. register recomputes it under a.mu.
func registryDigest(resources map[string]resource) [sha256.Size]byte {
	parts := make([]any, 0, 3*len(resources))
	for _, uri := range sortedKeys(resources) {
		r := resources[uri]
		parts = append(parts, uri, string(r.body), r.protocol)
	}
	return hashTuple(parts)
}

func hashTuple(parts []any) [sha256.Size]byte {
	encoded, err := json.Marshal(parts) // only strings and booleans
	if err != nil {
		panic(err) // no unsupported values can enter this private tuple
	}
	return sha256.Sum256(encoded)
}

func sortedKeys[V any](values map[string]V) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

type registryLoader map[string]resource

func (r registryLoader) Load(uri string) (any, error) {
	entry, ok := r[uri]
	if !ok {
		return nil, fmt.Errorf("validation: unregistered reference %q; external loading is prohibited", clip(uri))
	}
	if err := checkProfile(entry.document, uri); err != nil {
		return nil, err
	}
	return entry.document, nil
}

// Validate checks a decoded instance against the immutable compiled schema.
func (a *Adapter) Validate(schema *Compiled, instance any) error {
	return schema.Validate(instance)
}
