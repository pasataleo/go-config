# Architecture

Design decisions that the code and the README don't explain on their own.

## Repeated values

Whether a field takes one value or many is decided by its type alone, in `config.IsRepeated`, so every source agrees: a slice is repeated when its elements can be set from a string and the slice itself can't. A type that can set itself from a string wins, which is what lets `type Tags []string` with its own `SetString` stay a single value.

`config.SetStrings` builds a fresh slice rather than appending to the field. Sources run in priority order and the first to claim a field wins, so a flag replacing a default falls out of claiming; building fresh also means a field that already held a list isn't extended by accident.

`required` asks `config.IsMissing` instead of `IsZero`, since an empty, non-nil slice isn't zero but holds no values.

## Positional arguments

A source is handed one field at a time and never sees the struct, so `args` can't know an argument's position up front. It counts instead: each `arg` field the walk hands it takes the next position. The count lives in `cfg.Data()`, which is created per outermost `Assign`, so a second `Assign` starts again from the first argument, and `Finish` reads it to report arguments nothing took.

Counting is why `args` has to come before any source that could claim an `arg` field: a field claimed before `args` sees it is never counted, and every later argument would shift by one.

`args.Find` walks the struct itself rather than going through `config.Find`, because `config.Find` returns a map and the order is the whole point. It is also where the shape of the arguments is checked, since it is the one place that sees them all together: a program building its usage line calls it before any `Assign`.

## Resolve

`Resolve` runs from the walk's `Visit`, after the field's sources, so it sees the value a source may have put there, such as a module `inject` bound. The walk skips a field's `Visit` when one of its children failed, which is what keeps a half-populated struct from being resolved. The struct passed to `Assign` has no field of its own, so it is resolved once the walk finishes without errors.

A struct can be reached by more than one walk: `inject` populates a bound module with a nested `Assign`, which resolves the module as its root, and the outer walk then visits the field holding it. The `Config` keeps a set of what it has resolved, shared by every walk nested in one outermost `Assign`, and each struct is resolved once.
