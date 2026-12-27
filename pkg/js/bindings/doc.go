// Package bindings is the interfaces of pkg/js that are generated from their
// Web IDL by catherine (github.com/iansmith/catherine), as Blink generates
// bindings/core/v8 (bindings/generated_in_core.gni:762 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): for each, the Go interface the
// engine implements (generated.go), and the interface object and prototype
// that script sees over it (bindings.go).
//
// To add an interface, add its .idl file to the go:generate line, run
// `go generate ./pkg/js/bindings`, and implement the Go interface in pkg/js.
package bindings

//go:generate go run github.com/iansmith/catherine/cmd/webidl codegen -strict -pkg bindings -bindings dom_token_list.idl event.idl custom_event.idl message_event.idl toggle_event.idl progress_event.idl transition_event.idl animation_event.idl
