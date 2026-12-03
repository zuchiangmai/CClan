//go:build js

// Command cclan, built for the browser (GOOS=js GOARCH=wasm). It stays
// resident in a Web Worker and runs one command line per call of
// globalThis.cclan.run, against the worker's file system; see
// internal/cli/web/worker.js. Programs cclan would start (clan, git, ssh)
// are handed to the `cclan web` the page came from.
package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"syscall/js"

	"github.com/zuchiangmai/cclan/internal/clan"
	"github.com/zuchiangmai/cclan/internal/cli"
)

// jsWriter hands each write to a JS callback as a Uint8Array.
type jsWriter struct {
	fn js.Value
	fd int
}

func (w jsWriter) Write(p []byte) (int, error) {
	buf := js.Global().Get("Uint8Array").New(len(p))
	js.CopyBytesToJS(buf, p)
	w.fn.Invoke(w.fd, buf)
	return len(p), nil
}

// run(argv, {stdin, env, out, prog}) returns {done: Promise<exit code>, cancel()}.
// With prog ("clan" or "nix"), argv are that program's arguments, answered by
// cli.BrowserProgram.
func run(_ js.Value, a []js.Value) any {
	argv := make([]string, a[0].Length())
	for i := range argv {
		argv[i] = a[0].Index(i).String()
	}
	opts := a[1]
	stdin := ""
	if v := opts.Get("stdin"); v.Type() == js.TypeString {
		stdin = v.String()
	}
	var restore []func()
	if env := opts.Get("env"); env.Type() == js.TypeObject {
		keys := js.Global().Get("Object").Call("keys", env)
		for i := 0; i < keys.Length(); i++ {
			k := keys.Index(i).String()
			old, had := os.LookupEnv(k)
			_ = os.Setenv(k, env.Get(k).String())
			restore = append(restore, func() {
				if had {
					_ = os.Setenv(k, old)
				} else {
					_ = os.Unsetenv(k)
				}
			})
		}
	}
	out := opts.Get("out")
	stdout, stderr := jsWriter{out, 1}, jsWriter{out, 2}
	ctx, cancel := context.WithCancel(context.Background())
	var resolve js.Value
	promise := js.Global().Get("Promise").New(js.FuncOf(func(_ js.Value, r []js.Value) any {
		resolve = r[0]
		return nil
	}))
	go func() {
		code := 70
		defer func() {
			if p := recover(); p != nil {
				fmt.Fprintf(stderr, "cclan: internal error: %v\n", p)
			}
			for _, f := range restore {
				f()
			}
			cancel()
			resolve.Invoke(code)
		}()
		// {prog: "clan"} or "nix": answered here, where neither runs
		if prog := opts.Get("prog"); prog.Type() == js.TypeString {
			dir, _ := os.Getwd()
			code = cli.BrowserProgram(dir, prog.String(), argv, stdout, stderr)
			return
		}
		code = cli.Run(cli.Env{
			Context: ctx,
			Runner:  &clan.Host{Stdout: stdout, Stderr: stderr},
		}, argv, strings.NewReader(stdin), stdout, stderr)
	}()
	res := js.Global().Get("Object").New()
	res.Set("done", promise)
	res.Set("cancel", js.FuncOf(func(js.Value, []js.Value) any {
		cancel()
		return nil
	}))
	return res
}

func main() {
	api := js.Global().Get("Object").New()
	api.Set("run", js.FuncOf(run))
	api.Set("version", cli.Version)
	api.Set("info", js.FuncOf(func(_ js.Value, a []js.Value) any {
		return cli.WebInfoJSON(a[0].String())
	}))
	js.Global().Set("cclan", api)
	if ready := js.Global().Get("cclanReady"); ready.Type() == js.TypeFunction {
		ready.Invoke()
	}
	select {}
}
