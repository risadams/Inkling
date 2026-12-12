// Package defaultmail makes Inkling the system's default mail app: the one a mailto: link
// anywhere opens. Each system has its own way, and some leave the choice to the user in
// their own settings, which Inkling can only open for them.
package defaultmail

// State is what the page says about it.
type State struct {
	// Can is whether Inkling can do it, or open where the user does: false where it can only
	// say how (How).
	Can bool `json:"can"`
	// Is is whether Inkling is the default now; false too where it can't be told.
	Is bool `json:"is"`
	// Known is whether Is could be told.
	Known bool `json:"known"`
	// How is what the user does, said in a sentence: "" where Make does it all.
	How string `json:"how"`
}

// Service is what the page calls.
type Service struct {
	sys system
}

// system is one system's way.
type system struct {
	is   func() (bool, error) // nil where it can't be told
	make func() error         // nil where only the user can
	how  string
}

// New is the service for the system Inkling runs on.
func New() *Service { return &Service{sys: here()} }

// State says whether Inkling is the default mail app, and what it can do about it.
func (s *Service) State() State {
	st := State{Can: s.sys.make != nil, How: s.sys.how}
	if s.sys.is != nil {
		is, err := s.sys.is()
		st.Is, st.Known = is, err == nil
	}
	return st
}

// Make makes Inkling the default mail app, or opens the system's settings where the user
// chooses it, as the system has it.
func (s *Service) Make() error {
	if s.sys.make == nil {
		return errNotHere
	}
	return s.sys.make()
}
