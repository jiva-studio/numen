// Package texttemplate renders a template text with text/template, over the data of a new note and a closed set of functions.
package texttemplate

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"text/template"
	"time"

	"github.com/jiva-studio/numen/plugins/tools-templates/backend/domain/engine"
)

const runLimit = 5 * time.Second

// Funcs are functions a template may call besides the built-in ones.
type Funcs = template.FuncMap

// Renderer renders templates. Its functions are the built-in ones and those given to New.
type Renderer struct {
	extra Funcs
}

// New returns a renderer whose templates may also call extra. A built-in function is not replaced by one of the same name.
func New(extra Funcs) Renderer { return Renderer{extra: extra} }

// ListFields lists the fields a template asks, in the order the first pass reaches them.
func (r Renderer) ListFields(ctx context.Context, name, text string, data engine.Data) ([]engine.Field, error) {
	return r.collect(ctx, name, text, data, new(ids))
}

func (r Renderer) collect(ctx context.Context, name, text string, data engine.Data, issued *ids) ([]engine.Field, error) {
	pass := newPass(data, nil, issued)
	if _, err := r.execute(ctx, name, text, pass, "missingkey=zero"); err != nil {
		return nil, err
	}
	return pass.fields, nil
}

// Render renders a template. A field with no value given takes its default; a text given empty stays empty.
func (r Renderer) Render(ctx context.Context, name, text string, data engine.Data) (engine.Result, error) {
	issued := new(ids)
	fields, err := r.collect(ctx, name, text, data, issued)
	if err != nil {
		return engine.Result{}, err
	}
	values, err := engine.ResolveValues(fields, data.Values)
	if err != nil {
		return engine.Result{}, err
	}
	data.Values = values
	out, err := r.execute(ctx, name, text, newPass(data, values, issued), "missingkey=error")
	if err != nil {
		return engine.Result{}, err
	}
	return engine.Result{Text: out}, nil
}

func (r Renderer) execute(ctx context.Context, name, text string, p *pass, option string) (string, error) {
	funcs := getFuncs(p)
	for key, fn := range r.extra {
		if _, isBuiltin := funcs[key]; !isBuiltin {
			funcs[key] = fn
		}
	}
	parsed, err := template.New(name).Option(option).Funcs(funcs).Parse(text)
	if err != nil {
		return "", fmt.Errorf("%w: %w", engine.ErrTemplate, err)
	}
	guard(parsed)
	return run(ctx, parsed, p)
}

type outcome struct {
	text string
	err  error
}

func run(ctx context.Context, parsed *template.Template, p *pass) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, runLimit)
	defer cancel()
	data := p.getData()
	done := make(chan outcome, 1)
	go func() {
		out := limitedWriter{check: ctx.Err, text: strings.Builder{}}
		err := parsed.Execute(&out, data)
		done <- outcome{text: out.text.String(), err: err}
	}()
	select {
	case finished := <-done:
		if finished.err == nil {
			return finished.text, nil
		}
		if ctx.Err() == nil {
			return "", fmt.Errorf("%w: %w", engine.ErrTemplate, finished.err)
		}
	case <-ctx.Done():
	}
	p.stopped.Store(true)
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return "", fmt.Errorf("%w: %w", engine.ErrTemplate, engine.ErrTooSlow)
	}
	return "", ctx.Err()
}

type limitedWriter struct {
	check func() error
	text  strings.Builder
}

func (w *limitedWriter) Write(data []byte) (int, error) {
	if err := w.check(); err != nil {
		return 0, err
	}
	if w.text.Len()+len(data) > engine.MaxOutput {
		return 0, engine.ErrOutputTooLarge
	}
	return w.text.Write(data)
}
