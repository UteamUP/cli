package itagent

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"runtime"
	"time"
)

// EnrollOptions identifies the enrollment a person created on the web or through MCP.
type EnrollOptions struct {
	Platform, Tenant, Agent, Name, Proxy, Version string
	// Code asks for the setup code. It is only called once everything else is ready.
	Code func() ([]byte, error)
}

// Enrollment is what a reviewer compares with the web before approving.
type Enrollment struct {
	Name          string `json:"name"`
	Installation  string `json:"installationGuid"`
	KeyGeneration string `json:"keyGenerationGuid"`
	KeyStorage    string `json:"keyStorage"`
	APIOrigin     string `json:"apiOrigin"`
	// Unconfirmed is set when the connection dropped before UteamUP answered.
	Unconfirmed bool `json:"unconfirmed,omitempty"`
}

// CheckEnroll validates the options before anyone is asked for the single-use code.
func (o *EnrollOptions) CheckEnroll() error {
	if o.Platform != runtime.GOOS {
		return fmt.Errorf("--platform is %q but this server runs %s. Create a setup code for %s", o.Platform, runtime.GOOS, runtime.GOOS)
	}
	var err error
	if o.Tenant, err = ParseGUID(o.Tenant); err != nil {
		return fmt.Errorf("--tenant %w", err)
	}
	if o.Agent, err = ParseGUID(o.Agent); err != nil {
		return fmt.Errorf("--agent %w", err)
	}
	if !ValidVersion(o.Version) {
		return errors.New("only a released version of the CLI can enroll a server")
	}
	if o.Proxy != "" {
		if _, err = validProxy(o.Proxy); err != nil {
			return err
		}
	}
	if o.Name == "" {
		if o.Name, err = os.Hostname(); err != nil {
			return errors.New("this server has no readable name. Use --name")
		}
	}
	if o.Name = hostName(o.Name); o.Name == "" {
		return errors.New("--name needs letters or digits")
	}
	return nil
}

func enroll(ctx context.Context, store *Store, o EnrollOptions, tune func(*http.Transport)) (*Enrollment, error) {
	if err := o.CheckEnroll(); err != nil {
		return nil, err
	}
	if _, err := store.LoadState(); !errors.Is(err, ErrNotEnrolled) {
		return nil, errors.New("this server already has an enrollment. Run \"uteamup it agent status\", or remove it first")
	}
	machine, err := machineID(ctx)
	if err != nil {
		return nil, errors.New("this server could not be recognized")
	}
	state, err := newState(o.Tenant, o.Agent, o.Name, machine, time.Now())
	if err != nil {
		return nil, err
	}
	state.Proxy, state.Version = o.Proxy, o.Version
	ch, err := newChannel(state, tune)
	if err != nil {
		return nil, err
	}

	program, err := runningProgram()
	if err != nil {
		return nil, err
	}
	proof, err := newProver(program)()
	if err != nil {
		return nil, err
	}

	secret, err := o.Code()
	if err != nil {
		return nil, err
	}
	defer clear(secret)
	if !codePattern.Match(secret) {
		return nil, errors.New("the setup code is 64 characters, digits and a to f")
	}
	code := string(secret)

	place, err := ch.directory(ctx, code)
	if err != nil {
		return nil, enrollError(err)
	}
	state.Origin, state.Environment = place.Origin, place.Environment
	// Saved before the code is spent, so a lost answer cannot orphan an accepted enrollment.
	if err = store.saveState(state); err != nil {
		return nil, fmt.Errorf("could not save the enrollment: %w", err)
	}
	result := &Enrollment{Name: state.Name, Installation: state.Installation, KeyGeneration: state.KeyGeneration,
		KeyStorage: keyStorage, APIOrigin: state.Origin}
	if err = ch.enroll(ctx, code, o.Version, o.Platform, proof); err != nil {
		if unanswered(err) {
			result.Unconfirmed = true
			return result, nil
		}
		_ = store.remove(stateFile)
		return nil, enrollError(err)
	}
	return result, nil
}

func enrollError(err error) error {
	if errors.Is(err, errDenied) {
		return errors.New("UteamUP did not accept the setup code. It works once and for 10 minutes. Create a new one on the web")
	}
	return err
}
