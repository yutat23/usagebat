package config

import (
	"errors"
	"fmt"
)

// Problem is a refusal the settings page explains to the user. Code names
// the reason and Args carry its numbers, so the page can say it in the
// reader's language; Error is the English form used in logs and tests.
type Problem struct {
	Code string
	Args []any
}

// Problem codes.
const (
	// ProblemRange: Args are the inclusive minimum and maximum.
	ProblemRange = "range"
	// ProblemRequired: at least one value has to be given.
	ProblemRequired = "required"
	// ProblemColor: the value is not a #RRGGBB colour.
	ProblemColor = "color"
	// ProblemLayout: an unknown icon layout or design.
	ProblemLayout = "layout"
	// ProblemPathEmpty: a profile directory cannot be blank.
	ProblemPathEmpty = "pathEmpty"
	// ProblemAbbreviation: an icon abbreviation longer than two characters.
	ProblemAbbreviation = "abbreviation"
	// ProblemLastProfile: a service needs at least one account.
	ProblemLastProfile = "lastProfile"
	// ProblemLastSource: the icon needs at least one service.
	ProblemLastSource = "lastSource"
	// ProblemLastWindow: a manual period selection needs at least one period.
	ProblemLastWindow = "lastWindow"
	// ProblemThresholdOrder: the critical threshold has to stay below the
	// warning one, or the warning colour could never appear. Args are the
	// warning and critical values that would result.
	ProblemThresholdOrder = "thresholdOrder"
	// ProblemLastCollector: at least one service has to stay collected.
	ProblemLastCollector = "lastCollector"
	// ProblemDuplicateProfile: the directory is already one of the accounts.
	ProblemDuplicateProfile = "duplicateProfile"
	// ProblemPathMissing: no directory exists at the path given.
	ProblemPathMissing = "pathMissing"
	// ProblemNoSessions: the directory has never been used by Codex.
	ProblemNoSessions = "noSessions"
)

func (p *Problem) Error() string {
	switch p.Code {
	case ProblemRange:
		return fmt.Sprintf("value must be between %v and %v", p.Args...)
	case ProblemRequired:
		return "at least one value is required"
	case ProblemColor:
		return "colour must be #RRGGBB"
	case ProblemLayout:
		return "unsupported icon layout or design"
	case ProblemPathEmpty:
		return "profile directory cannot be empty"
	case ProblemAbbreviation:
		return "icon abbreviation must be at most two characters"
	case ProblemLastProfile:
		return "at least one account is required"
	case ProblemLastSource:
		return "the icon needs at least one service"
	case ProblemLastWindow:
		return "at least one period has to stay selected"
	case ProblemThresholdOrder:
		return fmt.Sprintf("critical (%v) must be below warning (%v)", p.Args[1], p.Args[0])
	case ProblemLastCollector:
		return "at least one service has to stay enabled"
	case ProblemDuplicateProfile:
		return "that directory is already an account"
	case ProblemPathMissing:
		return "no directory at that path"
	case ProblemNoSessions:
		return "the directory has no Codex sessions"
	}
	return p.Code
}

func problem(code string, args ...any) error { return &Problem{Code: code, Args: args} }

// Refuse builds a Problem outside this package, for checks that need the
// file system or a provider to make.
func Refuse(code string, args ...any) error { return problem(code, args...) }

// AsProblem reports the Problem behind err, if any.
func AsProblem(err error) (*Problem, bool) {
	var p *Problem
	ok := errors.As(err, &p)
	return p, ok
}
