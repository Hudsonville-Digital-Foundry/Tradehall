package automations

// The script engine. Scripts are JavaScript run by goja, a pure Go engine, behind the Engine
// interface so a stricter engine (QuickJS on WebAssembly, or a separate runner process) can replace
// it for hosted installs. Everything crosses the boundary as JSON, so a script only ever holds
// copies of data and has no way to reach Go values, the file system, the network, or the database
// except through the host functions below.

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"regexp"
	"runtime/metrics"
	"strings"
	"sync"
	"time"

	"github.com/dop251/goja"
)

// Host is what a script may ask Tradehall to do. Each method takes and returns JSON.
type Host interface {
	Log(line string)
	Fetch(request jsontext.Value) (any, error)
	Mail(message jsontext.Value) (any, error)
	Tool(name string, arguments jsontext.Value) (any, error)
}

type Limits struct {
	// Timeout is the most wall-clock time a run may take, host calls included.
	Timeout time.Duration
	// Memory is roughly how much the heap may grow during a run before it's stopped. goja can't
	// cap one script's memory, so a watchdog samples the process heap. Runs happen one at a time
	// per worker goroutine, so this is a safety net, not an exact quota; GOMEMLIMIT on the worker
	// is the hard cap.
	Memory uint64
}

type Engine interface {
	// Check reports a syntax error or a script without an entry point.
	Check(code string) error
	Run(ctx context.Context, code string, event jsontext.Value, host Host, limits Limits) error
}

// ScriptError is a problem in the script itself, reported to the person or agent who wrote it.
type ScriptError struct {
	Message string
}

func (e *ScriptError) Error() string { return e.Message }

var exportDefault = regexp.MustCompile(`(?m)^\s*export\s+default\s+`)

const entryHint = "A script exports its function: export default async function (event, tradehall) { ... }"

type gojaEngine struct{}

func (gojaEngine) source(code string) (string, error) {
	if len(exportDefault.FindAllStringIndex(code, -1)) != 1 {
		return "", &ScriptError{Message: entryHint}
	}

	return exportDefault.ReplaceAllString(code, "\nglobalThis.__main = "), nil
}

func (e gojaEngine) Check(code string) error {
	source, err := e.source(code)
	if err != nil {
		return err
	}
	if _, err := goja.Compile("automation.js", source, true); err != nil {
		return &ScriptError{Message: "The script has a syntax error: " + err.Error()}
	}

	return nil
}

// prelude builds the tradehall object from the host functions, then removes them from reach.
const prelude = `(function (host) {
	const json = (value) => (value === undefined ? "null" : JSON.stringify(value));
	const call = (fn, ...args) => JSON.parse(fn(...args));
	const format = (value) => (typeof value === "string" ? value : JSON.stringify(value));
	const log = (...values) => host.log(values.map(format).join(" "));
	const tradehall = Object.freeze({
		log,
		http: Object.freeze({
			fetch: (url, options) => call(host.fetch, json(Object.assign({}, options || {}, { url: String(url) }))),
		}),
		mail: Object.freeze({ send: (message) => call(host.mail, json(message)) }),
		tools: Object.freeze({ call: (name, args) => call(host.tool, String(name), json(args || {})) }),
	});
	globalThis.console = Object.freeze({ log, info: log, warn: log, error: log });
	return tradehall;
})`

const (
	stopTimeout = "timeout"
	stopMemory  = "memory"
	stopContext = "cancelled"
)

func (e gojaEngine) Run(ctx context.Context, code string, event jsontext.Value, host Host, limits Limits) (err error) {
	source, err := e.source(code)
	if err != nil {
		return err
	}
	program, err := goja.Compile("automation.js", source, true)
	if err != nil {
		return &ScriptError{Message: "The script has a syntax error: " + err.Error()}
	}

	vm := goja.New()
	vm.SetMaxCallStackSize(1024)

	stop := watch(ctx, vm, limits)
	defer stop()

	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("the script engine failed: %v", recovered)
		}
	}()

	tradehall, err := e.api(vm, host)
	if err != nil {
		return stopped(err, limits)
	}
	if _, err := vm.RunProgram(program); err != nil {
		return stopped(err, limits)
	}

	main, ok := goja.AssertFunction(vm.Get("__main"))
	if !ok {
		return &ScriptError{Message: entryHint}
	}
	parse, _ := goja.AssertFunction(vm.Get("JSON").ToObject(vm).Get("parse"))
	payload, err := parse(goja.Undefined(), vm.ToValue(string(event)))
	if err != nil {
		return stopped(err, limits)
	}

	result, err := main(goja.Undefined(), payload, tradehall)
	if err != nil {
		return stopped(err, limits)
	}

	if promise, ok := result.Export().(*goja.Promise); ok {
		switch promise.State() {
		case goja.PromiseStateRejected:
			return &ScriptError{Message: describe(promise.Result())}
		case goja.PromiseStatePending:
			return &ScriptError{Message: "The script's function never finished: it awaited something that never resolved."}
		}
	}

	return nil
}

func (gojaEngine) api(vm *goja.Runtime, host Host) (goja.Value, error) {
	answer := func(value any, err error) string {
		if err != nil {
			panic(vm.NewGoError(err))
		}
		encoded, err := json.Marshal(value)
		if err != nil {
			panic(vm.NewGoError(err))
		}

		return string(encoded)
	}

	functions := vm.NewObject()
	_ = functions.Set("log", func(line string) { host.Log(line) })
	_ = functions.Set("fetch", func(request string) string { return answer(host.Fetch(jsontext.Value(request))) })
	_ = functions.Set("mail", func(message string) string { return answer(host.Mail(jsontext.Value(message))) })
	_ = functions.Set("tool", func(name, arguments string) string {
		return answer(host.Tool(name, jsontext.Value(arguments)))
	})

	build, err := vm.RunString(prelude)
	if err != nil {
		return nil, err
	}
	fn, _ := goja.AssertFunction(build)

	return fn(goja.Undefined(), functions)
}

// watch interrupts the script when it runs too long, grows the heap too much, or ctx ends. The
// returned function stops watching.
func watch(ctx context.Context, vm *goja.Runtime, limits Limits) func() {
	done := make(chan struct{})
	var once sync.Once

	go func() {
		timer := time.NewTimer(limits.Timeout)
		defer timer.Stop()
		ticker := time.NewTicker(10 * time.Millisecond)
		defer ticker.Stop()
		baseline := heapBytes()

		for {
			select {
			case <-done:
				return
			case <-ctx.Done():
				vm.Interrupt(stopContext)
				return
			case <-timer.C:
				vm.Interrupt(stopTimeout)
				return
			case <-ticker.C:
				if limits.Memory > 0 && heapBytes() > baseline+limits.Memory {
					vm.Interrupt(stopMemory)
					return
				}
			}
		}
	}()

	return func() { once.Do(func() { close(done) }) }
}

var heapSample = []metrics.Sample{{Name: "/memory/classes/heap/objects:bytes"}}
var heapMu sync.Mutex

func heapBytes() uint64 {
	heapMu.Lock()
	defer heapMu.Unlock()
	metrics.Read(heapSample)
	if heapSample[0].Value.Kind() != metrics.KindUint64 {
		return 0
	}

	return heapSample[0].Value.Uint64()
}

// stopped turns an engine error into what the run log shows.
func stopped(err error, limits Limits) error {
	if interrupted, ok := errors.AsType[*goja.InterruptedError](err); ok {
		switch interrupted.Value() {
		case stopTimeout:
			return &ScriptError{Message: fmt.Sprintf("The script ran longer than %s and was stopped.", limits.Timeout)}
		case stopMemory:
			return &ScriptError{Message: fmt.Sprintf("The script used more than %d MB of memory and was stopped.", limits.Memory>>20)}
		default:
			return &ScriptError{Message: "The run was cancelled."}
		}
	}
	if exception, ok := errors.AsType[*goja.Exception](err); ok {
		return &ScriptError{Message: describe(exception.Value())}
	}
	if _, ok := errors.AsType[*goja.CompilerSyntaxError](err); ok {
		return &ScriptError{Message: "The script has a syntax error: " + err.Error()}
	}

	return err
}

func describe(value goja.Value) string {
	if value == nil || goja.IsUndefined(value) || goja.IsNull(value) {
		return "The script threw an error without a message."
	}
	if object, ok := value.(*goja.Object); ok {
		if message := object.Get("message"); message != nil && !goja.IsUndefined(message) {
			return strings.TrimSpace(message.String())
		}
	}

	return value.String()
}
