package ui

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/x/term"
)

// RunPlain asks the same questions as numbered lists, for screen readers and
// simple terminals.
func RunPlain(ctx context.Context, f *Flow, in *os.File, out io.Writer) error {
	p := plain{flow: f, in: bufio.NewReader(in), file: in, out: out}
	if state, err := term.GetState(in.Fd()); err == nil {
		// Ctrl+C while a key is being typed must not leave the terminal silent.
		interrupt := make(chan os.Signal, 1)
		signal.Notify(interrupt, os.Interrupt)
		defer signal.Stop(interrupt)
		go func() {
			<-interrupt
			_ = term.Restore(in.Fd(), state)
			p.say("")
			os.Exit(130)
		}()
	}
	if job := f.Prices(); job != nil {
		p.do(ctx, job)
	}
	for !f.Ended() && !f.Updating() {
		if err := p.ask(ctx); err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
	}
	return nil
}

type plain struct {
	flow *Flow
	in   *bufio.Reader
	file *os.File
	out  io.Writer
}

func (p *plain) say(lines ...string) {
	for _, line := range lines {
		_, _ = fmt.Fprintln(p.out, line)
	}
}

func (p *plain) do(ctx context.Context, job *Job) {
	for job != nil {
		if job.Label != "" {
			p.say(job.Label + "…")
		}
		if job.Cmd != nil {
			job.Cmd.Stdin, job.Cmd.Stdout, job.Cmd.Stderr = p.file, os.Stdout, os.Stderr
			job = job.After(job.Cmd.Run())
			continue
		}
		stop := p.report(job.Progress)
		next := job.Run(ctx)
		stop()
		job = next()
	}
}

// report prints how far a long job has come, every few seconds until stop.
func (p *plain) report(progress func() string) (stop func()) {
	if progress == nil {
		return func() {}
	}
	quit, ended := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(ended)
		tick := time.NewTicker(5 * time.Second)
		defer tick.Stop()
		for {
			select {
			case <-tick.C:
				p.say(progress())
			case <-quit:
				return
			}
		}
	}()
	return func() { close(quit); <-ended }
}

func (p *plain) line(prompt string) (string, error) {
	_, _ = fmt.Fprint(p.out, prompt+": ")
	text, err := p.in.ReadString('\n')
	if err != nil && text == "" {
		p.say("")
		return "", err
	}
	return strings.TrimSpace(text), nil
}

func (p *plain) ask(ctx context.Context) error {
	s := p.flow.Screen()
	p.say("")
	if s.Step > 0 {
		p.say(fmt.Sprintf("[%d/%d %s]", s.Step, Steps, s.StepName))
	}
	for _, text := range append([]string{s.Title, s.Text}, s.Rows...) {
		if text != "" {
			p.say(text)
		}
	}
	for _, text := range []string{s.Fail, s.Warn} {
		if text != "" {
			p.say("! " + text)
		}
	}
	if s.Kind == Secret {
		_, _ = fmt.Fprint(p.out, p.flow.t("plain.secret")+": ")
		var key string
		if term.IsTerminal(p.file.Fd()) && p.in.Buffered() == 0 {
			data, err := term.ReadPassword(p.file.Fd())
			p.say("")
			if err != nil {
				return err
			}
			key = string(data)
		} else {
			text, err := p.in.ReadString('\n')
			if err != nil && text == "" {
				return err
			}
			key = text
		}
		if strings.TrimSpace(key) == "" {
			p.flow.Back()
			return nil
		}
		p.do(ctx, p.flow.Submit(key))
		return nil
	}
	for i, o := range s.Options {
		line := fmt.Sprintf("%d. %s", i+1, o.Label)
		if o.Side != "" {
			line += " (" + o.Side + ")"
		}
		if o.Tag != "" {
			line += " [" + o.Tag + "]"
		}
		p.say(line)
		if o.Hint != "" {
			p.say("   " + strings.ReplaceAll(o.Hint, "\n", "\n   "))
		}
	}
	prompt := "plain.choose"
	if s.Kind == Pick {
		prompt = "plain.pick"
	}
	text, err := p.line(p.flow.t(prompt))
	if err != nil {
		return err
	}
	var chosen []int
	for _, field := range strings.Fields(text) {
		n, err := strconv.Atoi(field)
		if err != nil || n < 1 || n > len(s.Options) {
			p.say("! " + p.flow.t("plain.invalid"))
			return nil
		}
		chosen = append(chosen, n-1)
	}
	if len(chosen) == 0 || s.Kind == Choose && len(chosen) > 1 {
		p.say("! " + p.flow.t("plain.invalid"))
		return nil
	}
	if s.Kind == Pick {
		p.flow.groups = nil
		for _, i := range chosen {
			if id := s.Options[i].ID; !slices.Contains(p.ids(), id) {
				p.flow.Toggle(id)
			}
		}
		p.do(ctx, p.flow.Submit(""))
		return nil
	}
	id := s.Options[chosen[0]].ID
	if id == "quit" {
		return io.EOF
	}
	p.do(ctx, p.flow.Submit(id))
	return nil
}

func (p *plain) ids() (out []string) {
	for _, g := range p.flow.groups {
		out = append(out, string(g))
	}
	return out
}
