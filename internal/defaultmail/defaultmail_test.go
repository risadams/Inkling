package defaultmail

import (
	"errors"
	"testing"
)

func TestTheStateSaysWhatTheSystemAllows(t *testing.T) {
	made := 0
	s := &Service{sys: system{is: func() (bool, error) { return true, nil }, make: func() error { made++; return nil }}}
	if st := s.State(); st != (State{Can: true, Is: true, Known: true}) {
		t.Errorf("%+v", st)
	}
	if err := s.Make(); err != nil || made != 1 {
		t.Errorf("made %d: %v", made, err)
	}

	s = &Service{sys: system{is: func() (bool, error) { return false, errors.New("no xdg-mime") }, make: func() error { return nil }}}
	if st := s.State(); st.Known || st.Is || !st.Can {
		t.Errorf("unknown: %+v", st)
	}

	s = &Service{sys: system{how: "Choose it yourself."}}
	if st := s.State(); st != (State{How: "Choose it yourself."}) {
		t.Errorf("%+v", st)
	}
	if err := s.Make(); err == nil {
		t.Error("made the default where only the user can")
	}
}
