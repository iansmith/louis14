module louis14

go 1.26.2

require (
	github.com/andybalholm/brotli v1.2.0
	github.com/dop251/goja v0.0.0-20261227120842-3189570005ad
	github.com/go-text/typesetting v0.3.4
	github.com/iansmith/catherine v0.0.0-20261227180726-b5ce30986898
	github.com/srwiley/oksvg v0.0.0-20221011165216-be6e8873101c
	github.com/srwiley/rasterx v0.0.0-20220730225603-2ab79fcdd4ef
	golang.org/x/net v0.35.0
	golang.org/x/text v0.43.0
	mazarin/textshape v0.0.0-00010101000000-000000000000
)

replace github.com/fogleman/gg v1.3.0 => ./third_party/gg

replace mazarin/textshape => ../mazzy/mazarin/textshape

require (
	github.com/go-sourcemap/sourcemap v2.1.3+incompatible // indirect
	github.com/google/pprof v0.0.0-20230207041349-798e818bf904 // indirect
	golang.org/x/image v0.24.0 // indirect
)

// Upstream goja and fixes (LOU-1588, LOU-1617, LOU-1620): script that calls
// too deep, also through built-ins only, gets a RangeError it can catch,
// goja.Runtime.Interrupt stops a regular expression and promise jobs, and
// regular expressions match surrogates and have no groups but ECMAScript's; and
// a WeakMap, which each object of a binding is in, is cheap (LOU-1613). To go
// once upstream has them.
replace github.com/dop251/goja => github.com/iansmith/goja v0.0.0-20261227180300-699f51bb651f
