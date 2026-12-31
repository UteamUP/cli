package itagent

import (
	"context"
	"encoding/json"
	"errors"
	"math/rand/v2"
	"net/http"
	"runtime"
	"runtime/debug"
	"slices"
	"time"
)

const (
	cycleEvery     = time.Minute
	deniedEvery    = 5 * time.Minute
	directoryEvery = time.Hour
	maxBackoff     = 15 * time.Minute
	maxQueue       = 288
	drainPerCycle  = 20
	// Above this share of one processor over several cycles, the agent rests instead of reading.
	cpuShareLimit = 0.10
	cpuStrikes    = 5
	restFor       = 15 * time.Minute
)

// These end the service on purpose. The service manager does not restart it.
var (
	errCopied  = errors.New("this server looks like a copy of another enrolled server. Reading stopped. Remove the agent here and enroll again")
	errExpired = errors.New("the certificate of this agent expired. Remove the agent and enroll again with a new setup code")
	errTooOld  = errors.New("this agent version is withdrawn. Install the current version with \"uteamup it agent update\"")
)

// Stopped reports whether err is a deliberate, permanent stop rather than a crash.
func Stopped(err error) bool {
	return errors.Is(err, errCopied) || errors.Is(err, errExpired) || errors.Is(err, errTooOld)
}

type agent struct {
	store    *Store
	state    *State
	channel  *channel
	version  string
	progress progress
	queue    []sample
	status   Status

	now       func() time.Time
	collect   func(context.Context, []string) sample
	cpuTime   func() time.Duration
	proof     func() (*Proof, error)
	nextTry   time.Time
	failures  int
	directory time.Time
	taken     bool // this cycle already has its reading

	cpuSeen   time.Duration
	cpuAt     time.Time
	strikes   int
	restUntil time.Time
}

func newAgent(store *Store, version string, tune func(*http.Transport)) (*agent, error) {
	state, err := store.LoadState()
	if err != nil {
		return nil, err
	}
	ch, err := newChannel(state, tune)
	if err != nil {
		return nil, err
	}
	program, err := runningProgram()
	if err != nil {
		return nil, err
	}
	a := &agent{store: store, state: state, channel: ch, version: version,
		now: time.Now, collect: collect, cpuTime: processCPU, proof: newProver(program), queue: store.loadQueue(state)}
	// Missing or damaged progress is safe: nextSequence never goes below the clock.
	_ = store.readJSON(progressFile, &a.progress)
	if old, err := store.LoadStatus(); err == nil {
		a.status.LastContact, a.status.Dropped = old.LastContact, old.Dropped
	}
	a.status.Version, a.status.StartedAt = version, a.now().UTC()
	return a, nil
}

// Run is the service body. It returns nil when ctx ends and a Stopped error when it gives up.
func Run(ctx context.Context, dir, version string) error {
	if !ValidVersion(version) {
		return errors.New("only a released version can run as the agent")
	}
	runtime.GOMAXPROCS(1)
	debug.SetMemoryLimit(64 << 20)
	store, err := OpenStore(dir, false)
	if err != nil {
		return err
	}
	unlock, err := lockFile(store.path(lockName))
	if err != nil {
		return errors.New("the agent is already running")
	}
	defer unlock()
	if err = store.resumeUpdate(version); err != nil {
		return err
	}
	a, err := newAgent(store, version, nil)
	if err != nil {
		return err
	}
	machine, err := machineID(ctx)
	if err != nil {
		return errors.New("this server could not be recognized")
	}
	if machine != a.state.Machine {
		a.reportCopy(ctx)
		return a.finish(errCopied)
	}
	if a.state.Version != version {
		a.state.Version = version
		if err = store.saveState(a.state); err != nil {
			return err
		}
	}
	for {
		if err = a.cycle(ctx); err != nil {
			return err
		}
		pause := cycleEvery + time.Duration(rand.Int64N(int64(cycleEvery/5))) // spread the servers out
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(pause):
		}
	}
}

// reportCopy presents the pinned certificate with a new installation GUID. The server then
// quarantines the enrollment, so neither copy is trusted until a person decides.
func (a *agent) reportCopy(ctx context.Context) {
	_, _, _ = a.channel.challenge(ctx, newGUID())
}

func (a *agent) finish(err error) error {
	a.status.State, a.status.Problem, a.status.CheckedAt = "stopped", err.Error(), a.now().UTC()
	_ = a.store.writeJSON(statusFile, a.status)
	return err
}

// cycle does one round: ask for permission, read what is allowed, send what is waiting.
func (a *agent) cycle(ctx context.Context) error {
	now := a.now()
	if !now.Before(a.state.certificateExpires()) {
		return a.finish(errExpired)
	}
	if a.state.MinimumVersion != "" && versionLess(a.version, a.state.MinimumVersion) {
		return a.finish(errTooOld)
	}
	resting := a.tooBusy(now)
	a.taken = false

	var err error
	if !now.Before(a.nextTry) {
		err = a.exchange(ctx, resting)
		if ctx.Err() != nil {
			return nil
		}
		switch {
		case err == nil:
			a.failures, a.nextTry = 0, time.Time{}
			at := a.now().UTC()
			a.status.LastContact = &at
			a.status.State, a.status.Problem = "connected", ""
		case errors.Is(err, errDenied):
			a.failures, a.nextTry = 0, now.Add(deniedEvery)
			a.status.State = "waiting for approval"
			a.status.Problem = "UteamUP has not approved this server, or its access was removed"
		default:
			a.failures++
			a.nextTry = now.Add(min(cycleEvery<<min(a.failures-1, 6), maxBackoff))
			a.status.State, a.status.Problem = "not connected", err.Error()
			a.enqueue(ctx, resting)
		}
	} else if a.progress.Approved {
		a.enqueue(ctx, resting)
	}
	if resting {
		a.status.Problem = "reading is paused because the agent used too much processor time"
	}

	a.status.CheckedAt, a.status.Reads, a.status.Waiting = a.now().UTC(), a.progress.Reads, len(a.queue)
	a.status.ClockOff = 0
	if off := a.channel.skew; off.Abs() > 2*time.Minute {
		a.status.ClockOff = int64(off.Seconds())
	}
	if err := a.store.writeJSON(statusFile, a.status); err != nil {
		return err
	}
	return a.store.finishUpdate(a.version)
}

func (a *agent) exchange(ctx context.Context, resting bool) error {
	if a.now().Sub(a.directory) >= directoryEvery {
		// Best effort: an unreachable directory does not stop a working environment.
		if err := a.locate(ctx); errors.Is(err, errDenied) {
			return a.deny()
		}
	}
	challenge, spki, err := a.channel.challenge(ctx, a.state.Installation)
	if err != nil && !errors.Is(err, errRecipientChanged) {
		// The company may have moved. Only the directory decides where to go next; there is
		// no other address to fall back to.
		origin, environment := a.state.Origin, a.state.Environment
		if lookup := a.locate(ctx); errors.Is(lookup, errDenied) && errors.Is(err, errDenied) {
			return a.deny()
		} else if lookup != nil || (origin == a.state.Origin && environment == a.state.Environment) {
			if errors.Is(err, errDenied) {
				return a.pause()
			}
			return err
		}
		challenge, spki, err = a.channel.challenge(ctx, a.state.Installation)
	}
	if err != nil {
		if errors.Is(err, errDenied) {
			return a.pause()
		}
		return err
	}
	if _, known := a.state.Recipients[a.state.Environment]; !known {
		if a.state.Recipients == nil {
			a.state.Recipients = map[string][]byte{}
		}
		a.state.Recipients[a.state.Environment] = spki
		if err = a.store.saveState(a.state); err != nil {
			delete(a.state.Recipients, a.state.Environment)
			return err
		}
	}
	a.progress.Approved, a.progress.Reads = true, challenge.Reads
	a.enqueue(ctx, resting)
	return a.drain(ctx, challenge, spki)
}

// locate asks UteamUP which environment this company uses and follows a move.
func (a *agent) locate(ctx context.Context) error {
	reply, err := a.channel.directory(ctx, "")
	if err != nil {
		return err
	}
	a.directory = a.now()
	if reply.Origin == a.state.Origin && reply.Environment == a.state.Environment {
		return nil
	}
	old := *a.state
	a.state.Origin, a.state.Environment = reply.Origin, reply.Environment
	if err = a.store.saveState(a.state); err != nil {
		a.state.Origin, a.state.Environment = old.Origin, old.Environment
	}
	return err
}

// pause stops reading until access is confirmed again. Readings already waiting stay encrypted.
func (a *agent) pause() error {
	a.progress.Approved, a.progress.Reads = false, nil
	if err := a.store.writeJSON(progressFile, a.progress); err != nil {
		return err
	}
	return errDenied
}

// deny also deletes waiting readings: both the directory and the environment refused.
func (a *agent) deny() error {
	a.queue = nil
	if err := a.store.saveQueue(a.state, nil); err != nil {
		return err
	}
	return a.pause()
}

// enqueue takes one reading. With no permissions it is only a sign of life.
func (a *agent) enqueue(ctx context.Context, resting bool) {
	if !a.progress.Approved || a.taken {
		return
	}
	a.taken = true
	var s sample
	if !resting {
		s = a.collect(ctx, a.progress.Reads)
	}
	// Following the clock keeps the sequence rising after a restored backup or snapshot.
	a.progress.Sequence = max(a.progress.Sequence+1, a.now().UnixMilli())
	s.Sequence, s.Version = a.progress.Sequence, a.version
	if err := a.store.writeJSON(progressFile, a.progress); err != nil {
		a.status.Problem = "the agent could not save its place"
		return
	}
	a.queue = append(a.queue, s)
	if extra := len(a.queue) - maxQueue; extra > 0 {
		a.queue = slices.Delete(a.queue, 0, extra)
		a.status.Dropped += extra
	}
	a.saveQueue()
}

func (a *agent) saveQueue() {
	if err := a.store.saveQueue(a.state, a.queue); err != nil {
		a.status.Problem = "the agent could not save waiting readings"
	}
}

func (a *agent) drain(ctx context.Context, challenge challengeReply, spki []byte) error {
	defer a.saveQueue()
	proof, err := a.proof()
	if err != nil {
		return err // without proof UteamUP would quarantine this server
	}
	retried := false
	for sent := 0; len(a.queue) > 0 && sent < drainPerCycle; sent++ {
		if challenge.Nonce == "" {
			var err error
			if challenge, spki, err = a.channel.challenge(ctx, a.state.Installation); err != nil {
				return err
			}
			a.progress.Reads = challenge.Reads
		}
		s := a.queue[0].allowed(challenge.Reads)
		s.Version, s.Proof = a.version, proof
		payload, err := json.Marshal(s)
		if err != nil {
			return err
		}
		err = a.channel.values(ctx, challenge, spki, payload)
		clear(payload)
		challenge = challengeReply{} // every challenge is used once, also after a failure
		switch {
		case err == nil:
			a.queue, retried = a.queue[1:], false
		case errors.Is(err, errDenied) && !retried:
			retried = true // permission may have changed between the two requests
		case errors.Is(err, errDenied):
			// Access works but this reading is refused, for example because it did arrive earlier.
			a.queue, retried = a.queue[1:], false
			a.status.Dropped++
		default:
			return err
		}
	}
	return nil
}

func (a *agent) tooBusy(now time.Time) bool {
	used := a.cpuTime()
	if !a.cpuAt.IsZero() && now.After(a.cpuAt) {
		if share := float64(used-a.cpuSeen) / float64(now.Sub(a.cpuAt)); share > cpuShareLimit {
			a.strikes++
		} else {
			a.strikes = 0
		}
	}
	a.cpuSeen, a.cpuAt = used, now
	if a.strikes >= cpuStrikes {
		a.strikes, a.restUntil = 0, now.Add(restFor)
	}
	return now.Before(a.restUntil)
}
