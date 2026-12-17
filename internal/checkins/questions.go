package checkins

import "strings"

// CheckInSchemaVersion is stamped on every check-in row. Bump it whenever the question
// set below changes so historical rows stay interpretable against their own version.
const CheckInSchemaVersion = 1

type QuestionType string

const (
	QuestionTypeNumber QuestionType = "number"
	QuestionTypeYesNo  QuestionType = "yes_no"
	QuestionTypeDate   QuestionType = "date"
	QuestionTypeText   QuestionType = "text"
)

// ShowIf makes a question conditional: it is only active when answers[Key] == Equals.
type ShowIf struct {
	Key    string
	Equals string
}

// Question is one code-defined check-in question. The set mirrors intake (a mini
// re-intake), is ONE Your Company schema (not per-pharmacy), and is versioned in code.
type Question struct {
	Key    string
	Prompt string
	Type   QuestionType
	ShowIf *ShowIf
}

// checkInQuestionsV1 is the v1 question set (see memory telehealth-checkin-continuation-model).
var checkInQuestionsV1 = []Question{
	{Key: "height_in", Prompt: "Current height (inches)", Type: QuestionTypeNumber},
	{Key: "current_weight_lb", Prompt: "Current weight (pounds)", Type: QuestionTypeNumber},
	{Key: "on_glp1", Prompt: "Are you currently or recently on a GLP-1?", Type: QuestionTypeYesNo},
	{Key: "last_injection_date", Prompt: "Date of your last injection", Type: QuestionTypeDate, ShowIf: &ShowIf{Key: "on_glp1", Equals: "yes"}},
	{Key: "last_injection_units", Prompt: "Units of your last injection", Type: QuestionTypeNumber, ShowIf: &ShowIf{Key: "on_glp1", Equals: "yes"}},
	{Key: "glp1_months", Prompt: "How many months have you been on a GLP-1?", Type: QuestionTypeNumber, ShowIf: &ShowIf{Key: "on_glp1", Equals: "yes"}},
	{Key: "health_changes", Prompt: "Any new medications, surgery, or health change since we last saw you?", Type: QuestionTypeYesNo},
	{Key: "health_changes_detail", Prompt: "Please share the details", Type: QuestionTypeText, ShowIf: &ShowIf{Key: "health_changes", Equals: "yes"}},
	{Key: "other_notes", Prompt: "Anything else you'd like your practitioner to know?", Type: QuestionTypeYesNo},
	{Key: "other_notes_detail", Prompt: "Please share the details", Type: QuestionTypeText, ShowIf: &ShowIf{Key: "other_notes", Equals: "yes"}},
}

// Questions returns the current (v1) check-in question set.
func Questions() []Question {
	return checkInQuestionsV1
}

// isActive reports whether the question should be answered given the current answers.
func (q Question) isActive(answers map[string]string) bool {
	if q.ShowIf == nil {
		return true
	}
	return strings.EqualFold(strings.TrimSpace(answers[q.ShowIf.Key]), q.ShowIf.Equals)
}
