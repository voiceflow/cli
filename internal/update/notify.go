package update

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"
)

const (
	// CheckInterval is how long a looked-up latest version is trusted, and how
	// often the same notice may repeat.
	CheckInterval = 24 * time.Hour
	// checkTimeout bounds the background lookup.
	checkTimeout = 5 * time.Second
	// finishWait is the longest a command waits at exit for a lookup still in
	// flight. A lookup happens at most once per CheckInterval, so this is the
	// most any command is slowed, once a day.
	finishWait = 400 * time.Millisecond
)

// State is what the update check remembers between runs.
type State struct {
	CheckedAt     time.Time `json:"checkedAt"`
	Source        Source    `json:"source"`
	LatestVersion string    `json:"latestVersion,omitempty"`
	// PromptedVersion is the last version the user was asked about; each new
	// version is asked about once.
	PromptedVersion string `json:"promptedVersion,omitempty"`
	// SkippedVersion is a version the user declined; vf stays quiet about it.
	SkippedVersion string    `json:"skippedVersion,omitempty"`
	NoticedVersion string    `json:"noticedVersion,omitempty"`
	NoticedAt      time.Time `json:"noticedAt,omitempty"`
}

// StatePath returns where the state lives under home, beside config.yaml.
func StatePath(home string) string {
	return filepath.Join(home, ".config", "vf", "update-state.json")
}

// Notifier looks up the latest release in the background while a command
// runs, and afterwards either asks to update or prints a notice.
type Notifier struct {
	Install   Install
	GOOS      string
	StatePath string
	Checker   *Checker
	// Installer replaces a script install when the user accepts.
	Installer interface {
		Install(ctx context.Context, executable, version string) error
	}
	// Runner runs the package manager of an npm, pnpm, Yarn classic or Bun
	// global install when the user accepts. Nil prints the command instead.
	Runner CommandRunner
	Now    func() time.Time

	state State
	done  chan struct{}
	// fresh is the lookup's result, read only after done is closed.
	fresh string
}

// Start loads the saved state and, when it is stale or was for another
// source, starts looking up the latest version in the background.
func (n *Notifier) Start(ctx context.Context) {
	if n.Now == nil {
		n.Now = time.Now
	}
	n.state = loadState(n.StatePath)
	source := SourceFor(n.Install.Method)
	if n.checkedRecently(n.state, source) {
		return
	}
	// Record the attempt before it starts: a lookup that outlives the command
	// is never saved, and must not be retried by every short command after it.
	launch := false
	n.update(func(state *State) bool {
		// Another command may have checked since the state was loaded.
		if n.checkedRecently(*state, source) {
			return false
		}
		if state.Source != source {
			state.LatestVersion = ""
		}
		state.Source = source
		state.CheckedAt = n.Now()
		launch = true
		return true
	})
	if !launch {
		return
	}

	n.done = make(chan struct{})
	go func() {
		defer close(n.done)
		ctx, cancel := context.WithTimeout(ctx, checkTimeout)
		defer cancel()
		latest, err := n.Checker.Latest(ctx, source)
		if err != nil {
			return
		}
		n.fresh = latest
	}()
}

// checkedRecently reports whether state holds a check of source within
// CheckInterval; a time in the future (a changed clock) does not count.
func (n *Notifier) checkedRecently(state State, source Source) bool {
	age := n.Now().Sub(state.CheckedAt)
	return state.Source == source && age < CheckInterval && age > -time.Minute
}

// latest returns the newest known version, waiting up to wait for a lookup
// in flight, and records a finished lookup in the state.
func (n *Notifier) latest(wait time.Duration) string {
	source := SourceFor(n.Install.Method)
	if n.done != nil {
		select {
		case <-n.done:
			if n.fresh != "" {
				n.update(func(state *State) bool {
					if state.Source != source {
						return false
					}
					state.LatestVersion = n.fresh
					return true
				})
				return n.fresh
			}
		case <-time.After(wait):
		}
	}
	if n.state.Source != source {
		return ""
	}
	return n.state.LatestVersion
}

// FinishOptions is how a command ended and what the terminal allows.
type FinishOptions struct {
	// Interactive is true when vf may ask a question: stdin, stdout and stderr
	// are terminals, it is not CI or an agent, the output is for a person,
	// prompting is not turned off, and the command succeeded.
	Interactive bool
	// Failed is true when the command failed; vf then says nothing, so the
	// error stays the last thing printed, and only records the lookup.
	Failed bool
	Stdin  io.Reader
	Stderr io.Writer
	// FlushInput discards input typed before the prompt, so an Enter pressed
	// while the command ran is not read as yes. Nil skips it.
	FlushInput func()
}

// promptTimeout is how long the prompt waits for an answer before leaving
// the update to the notice, so a script or a chain of commands run at a
// terminal does not stall on it. Replaced in tests.
var promptTimeout = time.Minute

// promptInterrupts reports Ctrl-C while the prompt waits, and stops catching
// it when stop is called. Replaced in tests.
var promptInterrupts = func() (interrupts <-chan os.Signal, stop func()) {
	c := make(chan os.Signal, 1)
	signal.Notify(c, os.Interrupt)
	return c, func() { signal.Stop(c) }
}

// Finish runs after the command: it asks about a new version once, when it
// may ask, and otherwise prints a notice at most once per CheckInterval.
// Everything goes to stderr.
func (n *Notifier) Finish(ctx context.Context, opts FinishOptions) {
	latest := n.latest(finishWait)
	if opts.Failed || latest == "" || !newerThan(latest, n.Install.Version) {
		return
	}

	// Decide and reserve under the lock, against the state as it is now: a
	// command running alongside may have asked, or been told no, meanwhile.
	var prompt, notice bool
	n.update(func(state *State) bool {
		switch {
		case state.SkippedVersion == latest:
			return false
		case opts.Interactive && state.PromptedVersion != latest:
			state.PromptedVersion = latest
			prompt = true
		case state.NoticedVersion == latest && n.Now().Sub(state.NoticedAt) < CheckInterval:
			return false
		default:
			state.NoticedVersion = latest
			state.NoticedAt = n.Now()
			notice = true
		}
		return true
	})
	if prompt {
		n.prompt(ctx, latest, opts)
		return
	}
	if !notice {
		return
	}
	command, note := instructions(n.Install, latest, n.GOOS)
	fmt.Fprintf(opts.Stderr, "\nvf %s is available (you have %s). Update with: %s\n", latest, n.Install.Version, command)
	if note != "" {
		// For a project dependency the note says where to run the command;
		// run anywhere else, it would change the wrong project.
		fmt.Fprintln(opts.Stderr, note)
	}
}

// prompt asks to update to latest and acts on the answer.
func (n *Notifier) prompt(ctx context.Context, latest string, opts FinishOptions) {
	if opts.FlushInput != nil {
		opts.FlushInput()
	}
	fmt.Fprintf(opts.Stderr, "\nvf %s is available (you have %s). Update now? [Y/n] ", latest, n.Install.Version)
	answer, ok := readAnswer(opts.Stdin)
	if !ok {
		// No answer (end of input, Ctrl-C or the time limit): leave it for
		// the notice next time. The command's own exit code stands.
		fmt.Fprintln(opts.Stderr)
		return
	}
	switch strings.ToLower(strings.TrimSpace(answer)) {
	case "", "y", "yes":
		n.accept(ctx, latest, opts.Stderr)
	default:
		n.update(func(state *State) bool {
			state.SkippedVersion = latest
			return true
		})
		fmt.Fprintf(opts.Stderr, "Skipped vf %s; vf will not ask about it again. Update any time with: vf update\n", latest)
	}
}

// readAnswer reads a line from stdin, and reports false when there is none:
// end of input, Ctrl-C, or no answer within promptTimeout. A read still
// waiting then is abandoned; vf exits soon after.
func readAnswer(stdin io.Reader) (string, bool) {
	interrupts, stop := promptInterrupts()
	defer stop()
	type line struct {
		text string
		err  error
	}
	read := make(chan line, 1)
	go func() {
		text, err := bufio.NewReader(stdin).ReadString('\n')
		read <- line{text, err}
	}()
	timeout := time.NewTimer(promptTimeout)
	defer timeout.Stop()
	select {
	case l := <-read:
		return l.text, l.err == nil || l.text != ""
	case <-interrupts:
		return "", false
	case <-timeout.C:
		return "", false
	}
}

// accept runs the update for the install's channel. vf replaces a script
// install itself and runs the package manager of an npm, pnpm, Yarn classic
// or Bun global install; every other channel gets its exact command. So does
// a global install on Windows, where the running vf.exe is locked and the
// package manager could not replace it.
func (n *Notifier) accept(ctx context.Context, latest string, stderr io.Writer) {
	command, note := instructions(n.Install, latest, n.GOOS)
	if argv := globalCommand(n.Install, latest); argv != nil && n.Runner != nil && n.GOOS != "windows" {
		if !n.runPackageManager(ctx, argv, latest, stderr) {
			// The command was printed. Stay quiet about this version until
			// the next check rather than repeat it as a notice on every run.
			n.update(func(state *State) bool {
				state.NoticedVersion = latest
				state.NoticedAt = n.Now()
				return true
			})
		}
		return
	}
	if n.Install.Method == MethodScript && n.Installer != nil {
		err := n.Installer.Install(ctx, n.Install.Executable, latest)
		switch {
		case err == nil:
			fmt.Fprintf(stderr, "Updated vf to %s. The update applies from the next run.\n", latest)
			return
		case errors.Is(err, ErrNotWritable):
			// Escalating is the user's call, so print the command rather than
			// asking for more permissions.
			retry := "sudo " + VFCommand(n.GOOS, n.Install.Executable, "update --version "+latest+" --force")
			if n.GOOS == "windows" {
				retry = VFCommand(n.GOOS, n.Install.Executable, "update --version "+latest+" --force") + " (from a terminal run as administrator)"
			}
			fmt.Fprintf(stderr, "vf cannot write to the directory it is installed in. To update, run: %s\n", retry)
			return
		default:
			fmt.Fprintf(stderr, "Could not update vf: %v\nTo try again, run: %s\n", err, command)
			return
		}
	}
	fmt.Fprintf(stderr, "To update, run: %s\n", command)
	if note != "" {
		fmt.Fprintln(stderr, note)
	}
	fmt.Fprintln(stderr, "The update applies from the next run.")
}

func loadState(name string) State {
	var state State
	if data, err := os.ReadFile(name); err == nil {
		_ = json.Unmarshal(data, &state)
	}
	return state
}

// update re-reads the state under an exclusive lock, applies change, and
// writes the state when change returns true. Commands run in parallel, and a
// read-modify-write without the lock could ask twice about a version or lose
// a "no". If the lock cannot be taken, nothing changes and change never runs,
// so vf stays quiet rather than risk asking twice.
func (n *Notifier) update(change func(*State) bool) {
	if n.StatePath == "" {
		change(&n.state)
		return
	}
	unlock, err := lockState(n.StatePath)
	if err != nil {
		return
	}
	defer unlock()
	n.state = loadState(n.StatePath)
	if change(&n.state) {
		n.save()
	}
}

// lockState takes the state's lock file, waiting at most a second for
// another command, which holds it only to read and write a small file.
func lockState(statePath string) (func(), error) {
	if err := os.MkdirAll(filepath.Dir(statePath), 0o700); err != nil {
		return nil, err
	}
	file, err := os.OpenFile(statePath+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	deadline := time.Now().Add(time.Second)
	for {
		locked, err := tryLockFile(file)
		if err != nil {
			file.Close()
			return nil, err
		}
		if locked {
			return func() {
				_ = unlockFile(file)
				_ = file.Close()
			}, nil
		}
		if time.Now().After(deadline) {
			file.Close()
			return nil, errors.New("timed out waiting for the update state lock")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// save writes the state; the caller holds the lock.
func (n *Notifier) save() {
	data, err := json.MarshalIndent(n.state, "", "  ")
	if err != nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(n.StatePath), 0o700); err != nil {
		return
	}
	// Write and rename, so two vf processes never leave a torn file.
	tmp, err := os.CreateTemp(filepath.Dir(n.StatePath), ".update-state-*")
	if err != nil {
		return
	}
	_, writeErr := tmp.Write(append(data, '\n'))
	closeErr := tmp.Close()
	if writeErr != nil || closeErr != nil || os.Rename(tmp.Name(), n.StatePath) != nil {
		_ = os.Remove(tmp.Name())
	}
}
