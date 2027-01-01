// Package customfields reads and writes the fields a company defines for its own records,
// and the forms built from them. Names, values and form text are data: nothing here
// interprets them, and no call reaches an AI service.
package customfields

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/spf13/cobra"

	"github.com/uteamup/cli/internal/client"
	clierrors "github.com/uteamup/cli/internal/errors"
	"github.com/uteamup/cli/internal/security"
)

const (
	fieldsPath      = "/api/customfielddefinitions"
	formsPath       = "/api/formdefinitions"
	maxAnswers      = 100
	maxValueLength  = 4000
	maxSearchLength = 200
	// MaxSearchLimit is the largest page the search endpoint accepts.
	MaxSearchLimit = 200
	emptyGUID      = "00000000-0000-0000-0000-000000000000"

	// FieldFlag and ClearFlag are shared by every command that writes values.
	FieldFlag = "field"
	ClearFlag = "clear-field"
)

var (
	guidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
	targets     = []string{"WorkOrder", "Asset", "Part", "Tool", "Request", "Inspection"}
	formTargets = []string{"WorkOrder", "Inspection"}
	fieldTypes  = []string{"string", "integer", "float", "dateTime"}
	dateLayouts = []string{time.RFC3339Nano, "2006-01-02T15:04:05", "2006-01-02T15:04", time.DateOnly}
)

// Definition describes one field on one kind of record.
type Definition struct {
	GUID         string  `json:"guid"`
	TenantGUID   string  `json:"tenantGuid"`
	Name         string  `json:"name"`
	Key          string  `json:"key"`
	TargetEntity string  `json:"targetEntity"`
	FieldType    string  `json:"fieldType"`
	IsRequired   bool    `json:"isRequired"`
	IsHidden     bool    `json:"isHidden"`
	IsArchived   bool    `json:"isArchived"`
	SortOrder    int     `json:"sortOrder"`
	DefaultValue *string `json:"defaultValue"`
	CreatedAt    string  `json:"createdAt,omitempty"`
	UpdatedAt    string  `json:"updatedAt,omitempty"`
}

// NewDefinition is the body that creates a field.
type NewDefinition struct {
	Name, Key, TargetEntity, FieldType string
	IsRequired, IsHidden               bool
	SortOrder                          int
	DefaultValue                       *string
}

// Value is one saved answer on one record.
type Value struct {
	GUID             string  `json:"guid"`
	DefinitionGUID   string  `json:"customFieldDefinitionGuid"`
	FieldName        string  `json:"fieldName"`
	FieldKey         string  `json:"fieldKey"`
	FieldType        string  `json:"fieldType"`
	TargetEntity     string  `json:"targetEntity"`
	TargetEntityGUID string  `json:"targetEntityGuid"`
	Value            *string `json:"value"`
	IsHidden         bool    `json:"isHidden"`
	IsArchived       bool    `json:"isArchived"`
}

// Answer is a resolved value ready to send. A nil value clears the saved one.
type Answer struct {
	DefinitionGUID string  `json:"customFieldDefinitionGuid"`
	Value          *string `json:"value"`
}

// Assignment is a value the user addressed by field name, key or GUID.
type Assignment struct {
	Field string
	Value *string
}

// Service talks to the API for the length of one command. One command has one tenant and
// one identity, so definitions are cached per target here and never outlive a sign-in or a
// tenant switch. They are not written to disk: a field hidden a minute ago must stay hidden.
type Service struct {
	api     *client.APIClient
	visible map[string][]Definition
}

// New returns a service for one command.
func New(api *client.APIClient) *Service {
	return &Service{api: api, visible: map[string][]Definition{}}
}

// Target maps user input to the exact record kind used in API routes.
func Target(value string) (string, error) { return oneOf("record type", value, targets) }

// FormTarget is Target for the record kinds that can have forms.
func FormTarget(value string) (string, error) { return oneOf("form record type", value, formTargets) }

// FieldType maps user input to the exact field type.
func FieldType(value string) (string, error) { return oneOf("field type", value, fieldTypes) }

func oneOf(label, value string, allowed []string) (string, error) {
	for _, item := range allowed {
		if strings.EqualFold(strings.TrimSpace(value), item) {
			return item, nil
		}
	}
	return "", fmt.Errorf("invalid %s %q: use %s", label, security.SafeText(value), strings.Join(allowed, ", "))
}

// GUID validates a public identifier before it becomes part of a route.
func GUID(label, value string) (string, error) {
	value = strings.ToLower(strings.TrimSpace(value))
	if !guidPattern.MatchString(value) || value == emptyGUID {
		return "", fmt.Errorf("invalid %s: must be a non-empty GUID", label)
	}
	return value, nil
}

// AddFlags declares the flags that carry values by field name. StringArray keeps commas in values.
func AddFlags(cmd *cobra.Command) {
	cmd.Flags().StringArray(FieldFlag, nil, `Set a custom field, repeatable: --field "Name=value" (name, key or GUID); other fields keep their value`)
	cmd.Flags().StringArray(ClearFlag, nil, "Clear the saved value of a custom field, repeatable (name, key or GUID)")
}

// FromFlags reads the values given with AddFlags without contacting the server.
func FromFlags(cmd *cobra.Command) ([]Assignment, error) {
	set, err := cmd.Flags().GetStringArray(FieldFlag)
	if err != nil {
		return nil, err
	}
	cleared, err := cmd.Flags().GetStringArray(ClearFlag)
	if err != nil {
		return nil, err
	}
	var result []Assignment
	for _, item := range set {
		name, value, found := strings.Cut(item, "=")
		name = strings.TrimSpace(name)
		if !found || name == "" {
			return nil, errors.New(`invalid --field: use "Name=value"`)
		}
		if strings.TrimSpace(value) == "" {
			return nil, fmt.Errorf("--field %q has no value; use --clear-field to clear it", security.SafeText(name))
		}
		result = append(result, Assignment{Field: name, Value: &value})
	}
	for _, name := range cleared {
		if name = strings.TrimSpace(name); name == "" {
			return nil, errors.New("--clear-field cannot be empty")
		}
		result = append(result, Assignment{Field: name})
	}
	if len(result) > maxAnswers {
		return nil, fmt.Errorf("supply at most %d custom fields at a time", maxAnswers)
	}
	return result, nil
}

func (s *Service) call(ctx context.Context, method, path string, params map[string]any, result any) error {
	if ctx == nil {
		ctx = context.Background()
	}
	data, err := s.api.CallREST(ctx, method, path, params, nil, "custom-fields")
	if err != nil {
		return explain(err)
	}
	if result == nil {
		return nil
	}
	if err := json.Unmarshal(data, result); err != nil {
		return errors.New("unexpected custom field response from UteamUP")
	}
	return nil
}

func explain(err error) error {
	var apiErr *clierrors.APIError
	if !errors.As(err, &apiErr) {
		return err
	}
	switch apiErr.StatusCode {
	case http.StatusForbidden:
		return fmt.Errorf("custom fields and forms are an internal feature: it must be on for the active company, and you need Global Admin and permission for these records: %w", err)
	case http.StatusNotFound:
		return fmt.Errorf("not found in the active company, or the record is closed for changes: %w", err)
	case http.StatusConflict:
		return fmt.Errorf("it changed since it was read, or already exists; read it again before retrying: %w", err)
	}
	return err
}

// Definitions returns the active, visible fields of a target, read once per command.
func (s *Service) Definitions(ctx context.Context, target string) ([]Definition, error) {
	if cached, ok := s.visible[target]; ok {
		return cached, nil
	}
	all, err := s.fetchDefinitions(ctx, target, map[string]any{"includeArchived": false, "forExport": true})
	if err != nil {
		return nil, err
	}
	visible := make([]Definition, 0, len(all))
	for _, definition := range all {
		if !definition.IsHidden && !definition.IsArchived {
			visible = append(visible, definition)
		}
	}
	s.visible[target] = visible
	return visible, nil
}

// AdminDefinitions also returns hidden fields, and archived ones on request, for managing
// definitions. Their default values are left out.
func (s *Service) AdminDefinitions(ctx context.Context, target string, includeArchived bool) ([]Definition, error) {
	all, err := s.fetchDefinitions(ctx, target, map[string]any{"includeArchived": includeArchived})
	for i := range all {
		if all[i].IsHidden || all[i].IsArchived {
			all[i].DefaultValue = nil
		}
	}
	return all, err
}

func (s *Service) fetchDefinitions(ctx context.Context, target string, params map[string]any) ([]Definition, error) {
	result := []Definition{}
	if err := s.call(ctx, http.MethodGet, fieldsPath+"/entity/"+target, params, &result); err != nil {
		return nil, err
	}
	for _, definition := range result {
		if _, err := GUID("field GUID", definition.GUID); err != nil || definition.TargetEntity != target {
			return nil, errors.New("unexpected custom field response from UteamUP")
		}
	}
	return result, nil
}

// Create adds a field and drops the cached list it belongs to.
func (s *Service) Create(ctx context.Context, field NewDefinition) (Definition, error) {
	var result Definition
	if strings.TrimSpace(field.Name) == "" || utf8.RuneCountInString(field.Name) > 150 || utf8.RuneCountInString(field.Key) > 100 {
		return result, errors.New("supply a field name of 1 to 150 characters and a key of at most 100")
	}
	body := map[string]any{"name": strings.TrimSpace(field.Name), "targetEntity": field.TargetEntity, "fieldType": field.FieldType,
		"isRequired": field.IsRequired, "isHidden": field.IsHidden, "sortOrder": field.SortOrder}
	if field.Key != "" {
		body["key"] = field.Key
	}
	if field.DefaultValue != nil {
		value, err := checkValue("default", field.FieldType, *field.DefaultValue)
		if err != nil {
			return result, err
		}
		if len(utf16.Encode([]rune(value))) > 500 {
			return result, errors.New("the default value is longer than 500 characters")
		}
		body["defaultValue"] = value
	}
	err := s.call(ctx, http.MethodPost, fieldsPath, body, &result)
	delete(s.visible, field.TargetEntity)
	if result.IsHidden {
		result.DefaultValue = nil
	}
	return result, err
}

// Archive hides a field everywhere and keeps its saved values on the server.
func (s *Service) Archive(ctx context.Context, target, field string) (Definition, error) {
	definitions, err := s.AdminDefinitions(ctx, target, false)
	if err != nil {
		return Definition{}, err
	}
	definition, err := Resolve(definitions, target, field)
	if err != nil {
		return Definition{}, err
	}
	err = s.call(ctx, http.MethodPost, fieldsPath+"/"+strings.ToLower(definition.GUID)+"/archive", nil, nil)
	delete(s.visible, target)
	definition.IsArchived, definition.DefaultValue = true, nil
	return definition, err
}

// Resolve finds exactly one field by GUID, key or display name. Names may repeat, and one
// field's name may equal another's key, so more than one match is refused, never guessed.
func Resolve(definitions []Definition, target, field string) (Definition, error) {
	field = strings.TrimSpace(field)
	var matches []Definition
	for _, definition := range definitions {
		if strings.EqualFold(definition.GUID, field) {
			return definition, nil
		}
		if strings.EqualFold(definition.Key, field) || strings.EqualFold(strings.TrimSpace(definition.Name), field) {
			matches = append(matches, definition)
		}
	}
	switch len(matches) {
	case 1:
		return matches[0], nil
	case 0:
		return Definition{}, fmt.Errorf("no available %s field is called %q; see ut field list %s", target, security.SafeText(field), target)
	}
	choices := make([]string, len(matches))
	for i, match := range matches {
		choices[i] = security.SafeText(match.Key) + " (" + match.GUID + ")"
	}
	return Definition{}, fmt.Errorf("%q matches several %s fields; use the GUID of one: %s", security.SafeText(field), target, strings.Join(choices, ", "))
}

// Answers resolves and checks assignments before anything is written.
func (s *Service) Answers(ctx context.Context, target string, assignments []Assignment) ([]Answer, error) {
	if len(assignments) == 0 || len(assignments) > maxAnswers {
		return nil, fmt.Errorf("supply 1 to %d values with --field or --clear-field", maxAnswers)
	}
	definitions, err := s.Definitions(ctx, target)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	answers := make([]Answer, 0, len(assignments))
	for _, assignment := range assignments {
		definition, err := Resolve(definitions, target, assignment.Field)
		if err != nil {
			return nil, err
		}
		if seen[definition.GUID] {
			return nil, fmt.Errorf("field %q is given more than once", security.SafeText(definition.Name))
		}
		seen[definition.GUID] = true
		answer := Answer{DefinitionGUID: definition.GUID}
		if assignment.Value != nil {
			value, err := checkValue(definition.Name, definition.FieldType, *assignment.Value)
			if err != nil {
				return nil, err
			}
			answer.Value = &value
		} else if definition.IsRequired {
			return nil, fmt.Errorf("field %q is required and cannot be cleared", security.SafeText(definition.Name))
		}
		answers = append(answers, answer)
	}
	return answers, nil
}

func checkValue(name, fieldType, value string) (string, error) {
	invalid := func(expected string) (string, error) {
		return "", fmt.Errorf("field %q needs %s", security.SafeText(name), expected)
	}
	if !utf8.ValidString(value) || len(utf16.Encode([]rune(value))) > maxValueLength {
		return invalid(fmt.Sprintf("text of at most %d characters", maxValueLength))
	}
	if fieldType == "string" {
		return value, nil
	}
	value = strings.TrimSpace(value)
	switch fieldType {
	case "integer":
		if _, err := strconv.ParseInt(value, 10, 32); err != nil {
			return invalid("a whole number")
		}
	case "float":
		number, err := strconv.ParseFloat(value, 64)
		if err != nil || math.IsInf(number, 0) || math.IsNaN(number) || strings.ContainsAny(value, "xX_") {
			return invalid("a number with a decimal point, such as 3.5")
		}
	case "dateTime":
		for _, layout := range dateLayouts {
			if _, err := time.Parse(layout, value); err == nil {
				return value, nil
			}
		}
		return invalid("an ISO date or time, such as 2027-01-31 or 2027-01-31T08:00:00Z")
	default:
		return invalid("a field type this CLI version supports; update the CLI")
	}
	return value, nil
}

// Read returns the visible values on one record. Definitions are read after the values, so a
// field hidden in between is still left out.
func (s *Service) Read(ctx context.Context, target, record string) ([]Value, error) {
	values := []Value{}
	if err := s.call(ctx, http.MethodGet, fieldsPath+"/values/"+target+"/"+record, nil, &values); err != nil {
		return nil, err
	}
	delete(s.visible, target)
	return s.onlyVisible(ctx, target, values)
}

// Write saves only the given answers. The server keeps every field that is not named.
func (s *Service) Write(ctx context.Context, target, record string, answers []Answer) ([]Value, error) {
	values := []Value{}
	if err := s.call(ctx, http.MethodPut, fieldsPath+"/values/"+target+"/"+record, map[string]any{"values": answers}, &values); err != nil {
		return nil, err
	}
	return s.onlyVisible(ctx, target, values)
}

// Query filters a search over saved values.
type Query struct {
	Field, Text, Exact string
	Offset, Limit      int
}

// Validate checks a query without contacting the server.
func (q Query) Validate() error {
	if q.Offset < 0 || q.Offset > math.MaxInt32 || q.Limit < 1 || q.Limit > MaxSearchLimit {
		return fmt.Errorf("use --offset 0 or more and --limit 1 to %d", MaxSearchLimit)
	}
	if len(utf16.Encode([]rune(q.Text))) > maxSearchLength || len(utf16.Encode([]rune(q.Exact))) > maxValueLength {
		return fmt.Errorf("use at most %d characters to search, or %d for an exact value", maxSearchLength, maxValueLength)
	}
	return nil
}

// Search finds visible values across the records of one target.
func (s *Service) Search(ctx context.Context, target string, query Query) ([]Value, error) {
	params := map[string]any{"offset": query.Offset, "limit": query.Limit}
	if query.Field != "" {
		definitions, err := s.Definitions(ctx, target)
		if err != nil {
			return nil, err
		}
		definition, err := Resolve(definitions, target, query.Field)
		if err != nil {
			return nil, err
		}
		params["fieldGuid"] = definition.GUID
	}
	if query.Text != "" {
		params["search"] = query.Text
	}
	if query.Exact != "" {
		params["exactValue"] = query.Exact
	}
	values := []Value{}
	if err := s.call(ctx, http.MethodGet, fieldsPath+"/search/"+target, params, &values); err != nil {
		return nil, err
	}
	delete(s.visible, target)
	return s.onlyVisible(ctx, target, values)
}

func (s *Service) onlyVisible(ctx context.Context, target string, values []Value) ([]Value, error) {
	names, err := s.visibleByGUID(ctx, target)
	if err != nil {
		return nil, err
	}
	result := make([]Value, 0, len(values))
	for _, value := range values {
		if _, ok := names[strings.ToLower(value.DefinitionGUID)]; ok && !value.IsHidden && !value.IsArchived {
			result = append(result, value)
		}
	}
	return result, nil
}

func (s *Service) visibleByGUID(ctx context.Context, target string) (map[string]Definition, error) {
	definitions, err := s.Definitions(ctx, target)
	if err != nil {
		return nil, err
	}
	result := make(map[string]Definition, len(definitions))
	for _, definition := range definitions {
		result[strings.ToLower(definition.GUID)] = definition
	}
	return result, nil
}
