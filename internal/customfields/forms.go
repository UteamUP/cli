package customfields

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/uteamup/cli/internal/security"
)

// FormField is one field on a form. FieldName is filled in by the CLI and stays empty for a
// field that is hidden or archived.
type FormField struct {
	DefinitionGUID string `json:"customFieldDefinitionGuid"`
	FieldName      string `json:"fieldName,omitempty"`
	IsRequired     bool   `json:"isRequired"`
}

// Form is a form definition. Only an approved form accepts submissions.
type Form struct {
	GUID         string      `json:"guid"`
	TenantGUID   string      `json:"tenantGuid"`
	Name         string      `json:"name"`
	Description  *string     `json:"description"`
	TargetEntity string      `json:"targetEntity"`
	IsDraft      bool        `json:"isDraft"`
	IsArchived   bool        `json:"isArchived"`
	Revision     string      `json:"revision"`
	Fields       []FormField `json:"fields"`
	CreatedAt    string      `json:"createdAt,omitempty"`
	UpdatedAt    string      `json:"updatedAt,omitempty"`
}

// SubmittedValue is one answer in a submission.
type SubmittedValue struct {
	DefinitionGUID string  `json:"customFieldDefinitionGuid"`
	FieldName      string  `json:"fieldName"`
	Value          *string `json:"value"`
}

// Submission is a completed form on one record.
type Submission struct {
	GUID             string           `json:"guid"`
	SubmissionGUID   string           `json:"submissionGuid"`
	FormGUID         string           `json:"formDefinitionGuid"`
	FormRevision     string           `json:"formRevision"`
	FormName         string           `json:"formName"`
	TargetEntity     string           `json:"targetEntity"`
	TargetEntityGUID string           `json:"targetEntityGuid"`
	Values           []SubmittedValue `json:"values"`
	SubmittedBy      *string          `json:"submittedByUserGuid"`
	SubmittedAt      string           `json:"submittedAt"`
}

// Forms lists active forms, of one target or of all when target is empty.
func (s *Service) Forms(ctx context.Context, target string) ([]Form, error) {
	forms, err := s.fetchForms(ctx, target)
	if err != nil {
		return nil, err
	}
	for i := range forms {
		if err := s.nameFields(ctx, &forms[i]); err != nil {
			return nil, err
		}
	}
	return forms, nil
}

func (s *Service) fetchForms(ctx context.Context, target string) ([]Form, error) {
	var params map[string]any
	if target != "" {
		params = map[string]any{"targetEntity": target}
	}
	all := []Form{}
	if err := s.call(ctx, http.MethodGet, formsPath, params, &all); err != nil {
		return nil, err
	}
	forms := make([]Form, 0, len(all))
	for _, form := range all {
		if _, err := FormTarget(form.TargetEntity); err != nil || (target != "" && form.TargetEntity != target) {
			return nil, errors.New("unexpected form response from UteamUP")
		}
		if !form.IsArchived {
			forms = append(forms, form)
		}
	}
	return forms, nil
}

func (s *Service) nameFields(ctx context.Context, form *Form) error {
	names, err := s.visibleByGUID(ctx, form.TargetEntity)
	if err != nil {
		return err
	}
	for i := range form.Fields {
		form.Fields[i].FieldName = names[strings.ToLower(form.Fields[i].DefinitionGUID)].Name
	}
	return nil
}

// Draft creates a form that stays a draft until a person approves it in the web app. The CLI
// has no approve command on purpose.
func (s *Service) Draft(ctx context.Context, target, name, description string, fields, required []string) (Form, error) {
	var result Form
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 200 || utf8.RuneCountInString(description) > 1000 {
		return result, errors.New("supply a form name of 1 to 200 characters and a description of at most 1000")
	}
	if len(fields) == 0 || len(fields) > maxAnswers {
		return result, fmt.Errorf("supply 1 to %d form fields with --field", maxAnswers)
	}
	definitions, err := s.Definitions(ctx, target)
	if err != nil {
		return result, err
	}
	position := map[string]int{}
	items := make([]FormField, 0, len(fields))
	for _, field := range fields {
		definition, err := Resolve(definitions, target, field)
		if err != nil {
			return result, err
		}
		if _, duplicate := position[definition.GUID]; duplicate {
			return result, fmt.Errorf("field %q is given more than once", security.SafeText(definition.Name))
		}
		position[definition.GUID] = len(items)
		items = append(items, FormField{DefinitionGUID: definition.GUID, IsRequired: definition.IsRequired})
	}
	for _, field := range required {
		definition, err := Resolve(definitions, target, field)
		if err != nil {
			return result, err
		}
		index, ok := position[definition.GUID]
		if !ok {
			return result, fmt.Errorf("--require %q must also be given with --field", security.SafeText(definition.Name))
		}
		items[index].IsRequired = true
	}
	body := map[string]any{"name": name, "targetEntity": target, "fields": items}
	if description != "" {
		body["description"] = description
	}
	if err := s.call(ctx, http.MethodPost, formsPath, body, &result); err != nil {
		return result, err
	}
	return result, s.nameFields(ctx, &result)
}

// ResolveForm finds exactly one active form by GUID or name.
func (s *Service) ResolveForm(ctx context.Context, target, form string) (Form, error) {
	forms, err := s.fetchForms(ctx, target)
	if err != nil {
		return Form{}, err
	}
	form = strings.TrimSpace(form)
	var matches []Form
	for _, item := range forms {
		if strings.EqualFold(item.GUID, form) {
			return item, nil
		}
		if strings.EqualFold(strings.TrimSpace(item.Name), form) {
			matches = append(matches, item)
		}
	}
	switch len(matches) {
	case 1:
		return matches[0], nil
	case 0:
		return Form{}, fmt.Errorf("no active form is called %q; see ut form list", security.SafeText(form))
	}
	choices := make([]string, len(matches))
	for i, match := range matches {
		choices[i] = match.GUID + " (" + match.TargetEntity + ")"
	}
	return Form{}, fmt.Errorf("%q matches several forms; use the GUID of one: %s", security.SafeText(form), strings.Join(choices, ", "))
}

// FormAnswers resolves answers and checks that they fit the form.
func (s *Service) FormAnswers(ctx context.Context, form Form, assignments []Assignment) ([]Answer, error) {
	answers, err := s.Answers(ctx, form.TargetEntity, assignments)
	if err != nil {
		return nil, err
	}
	definitions, err := s.visibleByGUID(ctx, form.TargetEntity)
	if err != nil {
		return nil, err
	}
	given := map[string]bool{}
	for _, answer := range answers {
		given[strings.ToLower(answer.DefinitionGUID)] = answer.Value != nil && strings.TrimSpace(*answer.Value) != ""
	}
	onForm := map[string]bool{}
	var missing []string
	for _, field := range form.Fields {
		guid := strings.ToLower(field.DefinitionGUID)
		onForm[guid] = true
		definition, ok := definitions[guid]
		if !ok {
			return nil, errors.New("the form uses a field that is hidden or archived; a person must update the form in the web app")
		}
		if (field.IsRequired || definition.IsRequired) && !given[guid] {
			missing = append(missing, security.SafeText(definition.Name))
		}
	}
	for guid := range given {
		if !onForm[guid] {
			return nil, fmt.Errorf("field %q is not on this form", security.SafeText(definitions[guid].Name))
		}
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("the form needs a value for: %s", strings.Join(missing, ", "))
	}
	return answers, nil
}

// Submit sends a completed form. The same submission GUID, revision and values can be sent
// again safely: the server returns the first result.
func (s *Service) Submit(ctx context.Context, submissionGUID, revision, record string, form Form, answers []Answer) (Submission, error) {
	var result Submission
	body := map[string]any{"submissionGuid": submissionGUID, "formDefinitionGuid": form.GUID, "formRevision": revision,
		"targetEntity": form.TargetEntity, "targetEntityGuid": record, "values": answers}
	if err := s.call(ctx, http.MethodPost, formsPath+"/submissions", body, &result); err != nil {
		return result, err
	}
	if !strings.EqualFold(result.SubmissionGUID, submissionGUID) {
		return result, errors.New("unexpected form response from UteamUP")
	}
	return result, s.nameValues(ctx, form.TargetEntity, &result)
}

// Submissions lists the completed forms on one record.
func (s *Service) Submissions(ctx context.Context, target, record string) ([]Submission, error) {
	result := []Submission{}
	if err := s.call(ctx, http.MethodGet, formsPath+"/submissions/"+target+"/"+record, nil, &result); err != nil {
		return nil, err
	}
	for i := range result {
		if err := s.nameValues(ctx, target, &result[i]); err != nil {
			return nil, err
		}
	}
	return result, nil
}

// nameValues adds field names and drops answers to fields that are no longer visible.
func (s *Service) nameValues(ctx context.Context, target string, submission *Submission) error {
	names, err := s.visibleByGUID(ctx, target)
	if err != nil {
		return err
	}
	visible := make([]SubmittedValue, 0, len(submission.Values))
	for _, value := range submission.Values {
		if definition, ok := names[strings.ToLower(value.DefinitionGUID)]; ok {
			value.FieldName = definition.Name
			visible = append(visible, value)
		}
	}
	submission.Values = visible
	return nil
}
