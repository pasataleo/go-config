package config

import (
	"fmt"
	"reflect"
	"runtime"
	"strings"

	"github.com/pasataleo/go-errorsx/pkg/errorsx"
	"github.com/pasataleo/go-reflectx/pkg/reflectx"
)

// Source provides values for struct fields from a particular source (e.g.
// environment variables, flags, config files). Implementations are called for
// every exported field in the struct, including struct-typed fields, and should
// handle struct-typed fields gracefully (e.g. return nil/false).
type Source interface {
	Name() string
	Find(cfg *Config, path reflectx.Path, value reflect.Value, field reflect.StructField) (interface{}, error)
	Assign(cfg *Config, path reflectx.Path, value reflect.Value, field reflect.StructField) (bool, error)
}

// DynamicSource is an extension to the source interface in which bindings and
// tags are changed as the walk progresses. Enter is called on the way down,
// before a field's children are walked, and returns the Source that stands in
// for the receiver over that field: the field's own Assign sees it, so do the
// field's children, and so does the Enter of each of them. The field's siblings
// see what their shared parent returned. Returning the receiver leaves the
// subtree unchanged.
//
// As each walk should be idempotent, and not carry side effects, there is
// nothing to tear down. The walk holds no state of its own, so a scoped Source
// stops being reachable the moment the walk leaves the subtree it was made for,
// on every path out - including the ones an error cuts short.
//
// Enter reaches every DynamicSource, in source order. It is not subject to
// claiming the way Assign is, and only Assign consults it: Find never opens a
// scope, so it stays read-only.
type DynamicSource interface {
	Source
	Enter(cfg *Config, path reflectx.Path) (Source, error)
}

// Starter is an optional interface for Sources with work to do at the start of
// every Assign, before any field is visited. Assign calls Start on every source
// that implements it, in source order, once the sources have scoped themselves
// for the walk.
//
// Start is called on the Source that will assign the walk's fields, which for a
// DynamicSource is the scope its own Enter opened rather than the Source the
// caller holds. That is what lets the work belong to the one Assign: an inject
// Source installs the modules registered on it, and their bindings live for
// that walk and no longer, so every Assign starts from the same wiring rather
// than from whatever the last one left behind.
//
// A Source that is not a DynamicSource has no scope to be called in, so it is
// called on itself and whatever it does there outlives the walk like any other
// state it keeps. Implementing Starter alone is for a Source that wants a hook
// before the fields, not for one that wants its work undone afterwards.
type Starter interface {
	Start(cfg *Config) error
}

// Finisher is an optional interface for Sources with work to do at the end of
// every Assign, once every field has been visited. Assign calls Finish on every
// source that implements it, in source order, and its errors join the walk's
// own.
//
// It exists for checks that span fields rather than belonging to any one of
// them, which a source builds up in Data as the walk hands it one field at a
// time: oneof gathers its groups that way, and checks them here.
//
// Finish is called once per Assign the caller made, at the end of the
// outermost one. The Assigns a source makes itself through the Config it was
// handed - inject populating a module - are part of that walk, so what they
// record is in Data by the time Finish runs. Like Start, it is called on the
// Source that assigned the walk's fields, which for a DynamicSource is the
// scope its own Enter opened at the root.
type Finisher interface {
	Finish(cfg *Config) error
}

// AdditionalTargets is an optional interface for Sources that bring structs of
// their own to be populated, beyond the one a caller passes to Assign. A module
// registered on an inject Source is such a struct: it holds flags and
// environment variables like any other, but nothing the caller owns points at
// it, so without this there is no way to ask what fields it has.
//
// Find does not walk them. It reports the one struct it is given, and a caller
// that wants the program's whole field surface - for help text, say - gets it
// from Config.Find, which finds the fields of every additional target too.
type AdditionalTargets interface {
	AdditionalTargets() []interface{}
}

// FindChecker is an optional interface for Sources whose fields have to agree
// with each other, not just be valid one at a time. Find hands it everything
// the source found, in the struct and in every additional target, keyed by
// path, and panics with its error alongside the ones the fields reported.
//
// Like Find itself it runs before any Assign, so a program that disagrees with
// itself fails when it builds its help text, not when a user first gives the
// conflicting value.
type FindChecker interface {
	CheckFound(found map[string]interface{}) error
}

type Resolver interface {
	Resolve() error
}

// Config holds an ordered list of sources for populating struct fields.
// Sources are consulted in order, with earlier sources taking priority.
type Config struct {
	sources []Source

	// data is shared by every Config scoped from the root of one Assign, and
	// by the Assigns nested inside it. It is nil on the Config the caller
	// built, which is how Assign tells the outermost walk from a nested one.
	data map[string]any

	resolved map[any]bool
}

// Data is where sources share what they learn during one Assign, keyed by
// whatever each source documents it writes. It is created by the outermost
// Assign the caller makes, and shared with every Assign nested inside it, so a
// source can record something while assigning one field and another can read
// it while assigning a later one, or in Finish.
//
// There is no guarantee any key is there: the source that writes it may not be
// configured, or may not have reached it yet. Find has no walk to share, so
// Data is nil there.
func (config *Config) Data() map[string]any {
	return config.data
}

// New creates a Config with the given sources. Sources are tried in order
// during Assign, so earlier sources take priority.
func New(sources ...Source) *Config {
	return &Config{
		sources: sources,
	}
}

// enter derives the Config for one field from the Config of the field above it,
// giving every DynamicSource the chance to stand something else in for itself
// over that field and everything below it.
func (config *Config) enter(path reflectx.Path) (*Config, error) {
	scoped := &Config{
		sources:  make([]Source, len(config.sources)),
		data:     config.data,
		resolved: config.resolved,
	}

	var errs error
	for i, source := range config.sources {
		scoped.sources[i] = source

		dynamic, ok := source.(DynamicSource)
		if !ok {
			continue
		}

		next, err := dynamic.Enter(config, path)
		if err != nil {
			errs = errorsx.Append(errs, err)
			continue
		}
		if next != nil {
			scoped.sources[i] = next
		}
	}
	return scoped, errs
}

// Find queries all sources for every exported field in v and returns a map
// from field path to source name to the value that source would provide.
// Unlike Assign, all sources are queried regardless of priority, and neither
// Start nor Finish is called.
//
// It also finds the fields of every struct the sources bring along themselves,
// as AdditionalTargets reports them. Their paths start with the target's index,
// as 0.Host, so they can't collide with v's or each other's.
//
// Returned value is path -> tag -> value.
//
// Note: Find will initialize nil pointer fields in v as a side effect of
// traversal.
func (config *Config) Find(v interface{}) map[string]map[string]interface{} {
	found := findWithTargets(v, config.AdditionalTargets(), config.findIn)
	var errs error
	for _, source := range config.sources {
		errs = errorsx.Append(errs, checkFound(source, FilterBySource[interface{}](found, source.Name())))
	}
	panicOn(errs)
	return found
}

func checkFound(source Source, found map[string]interface{}) error {
	checker, ok := source.(FindChecker)
	if !ok {
		return nil
	}
	return checker.CheckFound(found)
}

func panicOn(err error) {
	if err == nil {
		return
	}
	errs := errorsx.Errors(err)
	msgs := make([]string, 0, len(errs))
	for _, err := range errs {
		msgs = append(msgs, fmt.Sprintf("%-v", err))
	}
	panic(strings.Join(msgs, "\n"))
}

func (config *Config) findIn(v interface{}) map[string]map[string]interface{} {
	found := make(map[string]map[string]interface{})
	err := reflectx.Walk(v, nil, func(path reflectx.Path, value reflect.Value, field reflect.StructField, _ interface{}) error {
		var errs error
		fs := map[string]interface{}{}
		for _, source := range config.sources {
			if found, err := source.Find(config, path, value, field); err != nil {
				errs = errorsx.Append(errs, err)
				continue
			} else if found != nil {
				fs[source.Name()] = found
			}
		}
		found[path.String()] = fs
		return errs
	})
	panicOn(err)
	return found
}

// Assign populates the exported fields of v by trying sources in order.
// For each field, the first source that claims it (returns true) wins, and
// remaining sources are skipped.
//
// Each field is assigned by the Config a DynamicSource opened for it, so a
// source that binds something while assigning one field publishes it only as
// far as the scope it is in. Assign opens a scope of its own around the whole
// walk: a source that binds something at the top level of v is still writing
// into the walk, not into the sources New was given, so nothing it does here
// outlives the call.
//
// An Assign made through a Config that a walk handed to a source is nested in
// that walk: it shares the walk's Data, and leaves Finish to the outermost.
func (config *Config) Assign(v interface{}) error {
	outermost := config.data == nil

	root, err := config.enter(nil)
	if err != nil {
		return err
	}
	if outermost {
		root.data = map[string]any{}
		root.resolved = map[any]bool{}
	}
	if err := root.start(); err != nil {
		return err
	}

	walker := reflectx.Walker{
		Enter: func(path reflectx.Path, _ reflect.Value, _ reflect.StructField, data interface{}) (interface{}, error) {
			return data.(*Config).enter(path)
		},
		Visit: func(path reflectx.Path, value reflect.Value, field reflect.StructField, data interface{}) error {
			scoped := data.(*Config)
			if err := scoped.assign(path, value, field); err != nil {
				return err
			}
			return scoped.resolve(path, value)
		},
	}

	// Finish runs even when the walk failed, so that a problem spanning fields
	// is reported alongside the ones found in them, as each field's own are.
	errs := walker.Walk(v, root)
	if errs == nil {
		errs = root.resolve(nil, reflect.ValueOf(v))
	}
	if outermost {
		if err := root.finish(); err != nil {
			errs = errorsx.Append(errs, err)
		}
	}
	return errs
}

// AdditionalTargets returns every struct the sources bring along themselves, in
// source order. Each is a non-nil pointer to a struct, ready to pass to Find or
// Assign.
//
// The answer does not depend on a walk having run, so help text does not have
// to assign anything to be complete.
func (config *Config) AdditionalTargets() []interface{} {
	return targetsOf(config.sources)
}

func targetsOf[S any](sources []S) []interface{} {
	var targets []interface{}
	for _, source := range sources {
		if source, ok := any(source).(AdditionalTargets); ok {
			targets = append(targets, source.AdditionalTargets()...)
		}
	}
	return targets
}

func findWithTargets[T any](v interface{}, targets []interface{}, find func(interface{}) map[string]T) map[string]T {
	found := find(v)
	for index, target := range targets {
		for path, value := range find(target) {
			found[fmt.Sprintf("%d.%s", index, path)] = value
		}
	}
	return found
}

// start gives every Starter its chance to act before the walk visits anything.
// It runs on the scoped sources, so a DynamicSource is called as the scope it
// opened and whatever it does there goes when the walk does; one that did not
// scope itself is called as itself. Errors aggregate rather than stopping at
// the first, the same way the walk's own do.
func (config *Config) start() error {
	var errs error
	for _, source := range config.sources {
		starter, ok := source.(Starter)
		if !ok {
			continue
		}
		if err := starter.Start(config); err != nil {
			errs = errorsx.Append(errs, errorsx.Annotate(err, "source", source.Name()))
		}
	}
	return errs
}

// finish gives every Finisher its chance to act once the outermost walk is
// over, called on the same scoped sources start was. Errors aggregate rather than stopping
// at the first.
func (config *Config) finish() error {
	var errs error
	for _, source := range config.sources {
		finisher, ok := source.(Finisher)
		if !ok {
			continue
		}
		if err := finisher.Finish(config); err != nil {
			errs = errorsx.Append(errs, err)
		}
	}
	return errs
}

// assign offers one field to each of the config's sources in turn, and is where
// priority is applied: the first source to claim the field wins and the rest do
// not see it.
func (config *Config) assign(path reflectx.Path, value reflect.Value, field reflect.StructField) error {
	var errs error
	for _, source := range config.sources {
		f, err := source.Assign(config, path, value, field)
		if err != nil {
			errs = errorsx.Append(errs, err)
		}
		if f {
			break // stop once a source has claimed the value
		}
	}
	return errs
}

func (config *Config) resolve(path reflectx.Path, value reflect.Value) error {
	target, ok := resolvable(value)
	if !ok || config.resolved[target] {
		return nil
	}
	config.resolved[target] = true

	err := target.Resolve()
	if err == nil || len(path) == 0 {
		return err
	}
	return errorsx.Annotate(err, "path", path)
}

func resolvable(value reflect.Value) (Resolver, bool) {
	for value.Kind() == reflect.Pointer || value.Kind() == reflect.Interface {
		if value.IsNil() {
			return nil, false
		}
		value = value.Elem()
	}
	if value.Kind() != reflect.Struct || !value.CanAddr() || !declaresResolve(value.Type()) {
		return nil, false
	}
	resolver, ok := value.Addr().Interface().(Resolver)
	return resolver, ok
}

func declaresResolve(t reflect.Type) bool {
	return declaresMethod(t, "Resolve") || declaresMethod(reflect.PointerTo(t), "Resolve")
}

func declaresMethod(t reflect.Type, name string) bool {
	method, ok := t.MethodByName(name)
	if !ok {
		return false
	}
	fn := runtime.FuncForPC(method.Func.Pointer())
	if fn == nil {
		return true
	}
	file, _ := fn.FileLine(fn.Entry())
	return file != "<autogenerated>"
}

// Find queries a single source for every exported field in v and returns a map
// from field path to the value that source would provide.
//
// Note: Find will initialize nil pointer fields in v as a side effect of
// traversal.
//
// It also finds the fields of every struct source and sources bring along
// themselves, such as the modules registered on an inject Source, with paths
// starting with the struct's index among them, as Config.Find does.
//
// Find never calls Start. Reporting what a program's fields are should not run
// a Source's side effects, so anything that only exists once a walk has begun -
// the bindings an inject module installs, say - is not reported here.
func Find(source Source, v interface{}, sources ...AdditionalTargets) map[string]interface{} {
	targets := append(targetsOf([]Source{source}), targetsOf(sources)...)
	found := findWithTargets(v, targets, func(v interface{}) map[string]interface{} {
		return findOne(source, v)
	})
	panicOn(checkFound(source, found))
	return found
}

func findOne(source Source, v interface{}) map[string]interface{} {
	cfg := New(source)
	found := map[string]interface{}{}
	err := reflectx.Walk(v, nil, func(path reflectx.Path, value reflect.Value, field reflect.StructField, _ interface{}) error {
		if f, err := source.Find(cfg, path, value, field); err != nil {
			return err
		} else if f != nil {
			found[path.String()] = f
		}
		return nil
	})
	panicOn(err)
	return found
}

// Assign populates the exported fields of v using a single source.
func Assign(source Source, v interface{}) error {
	return New(source).Assign(v)
}

func FilterBySource[T any](found map[string]map[string]interface{}, want string) map[string]T {
	fs := make(map[string]T)
	for k, vs := range found {
		v, ok := vs[want]
		if !ok {
			continue
		}
		fs[k] = v.(T)
	}
	return fs
}
