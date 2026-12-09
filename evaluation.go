package raoh

import "fmt"

// EvaluationLimitExceededError is a run of a decoder that stopped before it
// had an answer, because it would have gone deeper into [Lazy] decoders than a
// run goes: 128, as the Raoh Specification fixes for every implementation.
//
// A stopped run says nothing about whether the input conforms, so it is not an
// issue and no decoder takes it for one: Fallback does not replace it, OneOf
// does not go on to the next alternative, and an Object, List or Dict neither
// gathers it nor decodes another part after it. It ends the whole run, and
// Decode returns it as the error, found with
// errors.AsType[*raoh.EvaluationLimitExceededError].
//
// It keeps the limit and where the run stopped, as a location alone, and its
// message is written from those two whenever it is asked for.
type EvaluationLimitExceededError struct {
	limit int
	at    *pathNode
}

// Limit returns the deepest a run goes into Lazy decoders.
func (e *EvaluationLimitExceededError) Limit() int { return e.limit }

// Path returns where the Lazy the run did not enter is. The path is part of
// no run.
func (e *EvaluationLimitExceededError) Path() Path { return Path{node: e.at} }

// Error says the limit and where the run stopped, as Limit and Path do. The
// path is written as [Issue.String] writes one: a character of a member name
// that is not graphic, such as a newline, as a Go escape, and a backslash as
// two.
func (e *EvaluationLimitExceededError) Error() string {
	return fmt.Sprintf("raoh: a run would go deeper than %d lazy decoders at %s", e.limit, e.Path().logText("the root"))
}
