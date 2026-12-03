//go:build js

package clan

import (
	"context"
	"errors"
	"fmt"
	"io"
	"syscall/js"
)

// Host is the Runner of cclan in the browser. A browser cannot start a
// program, so every command goes to globalThis.cclanHost.exec, which the
// page connects to the `cclan web` it was loaded from; that server runs it
// only if it is on its list (git that reads, clan that reads) and streams
// the output back. Without a server, nothing runs and the error says why.
type Host struct {
	Stdout io.Writer
	Stderr io.Writer
}

// HostResult is what one command on the host ended with.
type hostResult struct {
	code int
	out  []byte
	err  string
}

func (h *Host) exec(ctx context.Context, c Cmd, stream bool) (hostResult, error) {
	host := js.Global().Get("cclanHost")
	if host.Type() != js.TypeObject {
		return hostResult{}, fmt.Errorf("%s: this page has no host to run it on; open it from `cclan web`", c.String())
	}
	args := js.Global().Get("Array").New()
	for _, a := range c.Args {
		args.Call("push", a)
	}
	opts := js.Global().Get("Object").New()
	var onOut js.Func
	if stream && h.Stdout != nil {
		onOut = js.FuncOf(func(_ js.Value, a []js.Value) any {
			b := make([]byte, a[1].Length())
			js.CopyBytesToGo(b, a[1])
			if a[0].Int() == 2 && h.Stderr != nil {
				_, _ = h.Stderr.Write(b)
			} else {
				_, _ = h.Stdout.Write(b)
			}
			return nil
		})
		defer onOut.Release()
		opts.Set("out", onOut)
	}
	handle := host.Call("exec", c.Name, args, opts)
	type answer struct {
		v   js.Value
		err error
	}
	ch := make(chan answer, 1)
	ok := js.FuncOf(func(_ js.Value, a []js.Value) any { ch <- answer{v: a[0]}; return nil })
	bad := js.FuncOf(func(_ js.Value, a []js.Value) any {
		ch <- answer{err: errors.New(js.Global().Get("String").Invoke(a[0]).String())}
		return nil
	})
	defer ok.Release()
	defer bad.Release()
	handle.Get("done").Call("then", ok, bad)
	var ans answer
	select {
	case ans = <-ch:
	case <-ctx.Done():
		handle.Call("cancel")
		ans = <-ch
		if ans.err == nil {
			ans.err = ctx.Err()
		}
	}
	if ans.err != nil {
		return hostResult{}, fmt.Errorf("%s: %w", c.String(), ans.err)
	}
	r := hostResult{code: ans.v.Get("code").Int(), err: ans.v.Get("err").String()}
	if o := ans.v.Get("out"); o.Type() == js.TypeObject {
		r.out = make([]byte, o.Length())
		js.CopyBytesToGo(r.out, o)
	}
	return r, nil
}

// Run implements Runner: the output streams into the terminal as it comes.
func (h *Host) Run(ctx context.Context, c Cmd) error {
	r, err := h.exec(ctx, c, true)
	if err != nil {
		return err
	}
	if r.code != 0 {
		return fmt.Errorf("%s: exit status %d", c.String(), r.code)
	}
	return nil
}

// Output implements Runner.
func (h *Host) Output(ctx context.Context, c Cmd) ([]byte, error) {
	r, err := h.exec(ctx, c, false)
	if err != nil {
		return nil, err
	}
	if r.code != 0 {
		msg := r.err
		if msg == "" {
			msg = fmt.Sprintf("exit status %d", r.code)
		}
		return r.out, fmt.Errorf("%s: %s", c.String(), msg)
	}
	return r.out, nil
}

// LookPath implements Runner: the host has what its server says it has.
func (h *Host) LookPath(name string) (string, error) {
	host := js.Global().Get("cclanHost")
	if host.Type() != js.TypeObject {
		return "", fmt.Errorf("%s: not in the browser; open this page from `cclan web`", name)
	}
	have := host.Get("programs")
	if have.Type() == js.TypeObject {
		if p := have.Get(name); p.Type() == js.TypeString {
			return p.String(), nil
		}
	}
	return "", fmt.Errorf("%s: not on the host", name)
}
