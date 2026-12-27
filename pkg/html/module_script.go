package html

// moduleScriptSource returns the classic script that does what the module
// script source does (ModuleScript, core/script/module_script.h). goja has no
// modules, so there is no Blink analog for the rewriting: the body of a strict
// async function may await, keeps its declarations to itself and has no this,
// as a module's does. Its promise is rejected with an exception that ends it,
// which is then reported (V8ScriptRunner::EvaluateModule,
// bindings/core/v8/v8_script_runner.cc:1027-1036 @
// feb46ee808abee961e9321277b70b55697d3f8ad), here by a timer that throws it.
// An import or export declaration is still a syntax error.
//
// The source keeps its line numbers, and may end in a comment.
func moduleScriptSource(source string) string {
	return `(async function() { "use strict"; ` + source +
		"\n})().catch(function(e) { setTimeout(function() { throw e; }); })"
}
