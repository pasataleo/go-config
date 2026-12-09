# Architecture

Design decisions that the code and the README don't explain on their own.

## Repeated values

Whether a field takes one value or many is decided by its type alone, in `config.IsRepeated`, so every source agrees: a slice is repeated when its elements can be set from a string and the slice itself can't. A type that can set itself from a string wins, which is what lets `type Tags []string` with its own `SetString` stay a single value.

`config.SetStrings` builds a fresh slice rather than appending to the field. Sources run in priority order and the first to claim a field wins, so a flag replacing a default falls out of claiming; building fresh also means a field that already held a list isn't extended by accident.

`required` asks `config.IsMissing` instead of `IsZero`, since an empty, non-nil slice isn't zero but holds no values.
