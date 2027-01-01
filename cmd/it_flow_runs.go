package cmd

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"

	"github.com/spf13/cobra"
)

type flowStep struct {
	Step        string         `json:"step"`
	Description string         `json:"description"`
	Success     bool           `json:"success"`
	Error       string         `json:"error,omitempty"`
	Data        map[string]any `json:"data,omitempty"`
}

type flowExecution struct {
	Success    bool           `json:"success"`
	Message    string         `json:"message"`
	Steps      []flowStep     `json:"steps"`
	ResultData map[string]any `json:"resultData,omitempty"`
}

func printFlowSteps(out io.Writer, steps []flowStep) {
	if len(steps) == 0 {
		return
	}
	rows := [][]string{{"STEP", "RESULT", "DETAIL"}}
	for _, step := range steps {
		state := "ok"
		if !step.Success {
			state = "failed"
		}
		rows = append(rows, []string{step.Step, state, firstText(step.Error, step.Description)})
	}
	printFlowRows(out, rows)
}

// finish prints a live execution and fails the command when the workflow did not start or stopped.
func (f flowCLI) finish(cmd *cobra.Command, result flowExecution) error {
	runGUID, _ := result.ResultData["runGuid"].(string)
	if err := f.emit(result, func() {
		out := cmd.OutOrStdout()
		printFlowSteps(out, result.Steps)
		fmt.Fprintln(out, plainTableText(result.Message))
		if validPublicGUID(runGUID) {
			fmt.Fprintf(out, "Follow it: ut it flow detail %s\n", runGUID)
		}
	}); err != nil {
		return err
	}
	if !result.Success {
		return fmt.Errorf("the workflow did not succeed: %s", plainTableText(result.Message))
	}
	return nil
}

func (f flowCLI) run() *cobra.Command {
	var entityType, entityGUID string
	cmd := &cobra.Command{
		Use: "run <flow-guid>", Args: cobra.ExactArgs(1),
		Short: "Start the published version now and carry out its actions",
		Long:  "Start the published version now and carry out its actions. The workflow must be turned on. Use test to simulate the draft.",
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := flowGUID("flow", args[0])
			if err != nil {
				return err
			}
			if (entityType == "") != (entityGUID == "") {
				return errors.New("use --entity-type and --entity-guid together")
			}
			body := map[string]any{}
			if entityGUID != "" {
				if entityGUID, err = flowGUID("entity", entityGUID); err != nil {
					return err
				}
				body["entityType"], body["entityGuid"] = entityType, entityGUID
			}
			api, err := f.factory()
			if err != nil {
				return err
			}
			var result flowExecution
			if err = flowCall(cmd.Context(), api, http.MethodPost, "/by-guid/"+id+"/trigger", body, &result); err != nil {
				return unconfirmed(err, "ut it flow runs "+id)
			}
			return f.finish(cmd, result)
		},
	}
	cmd.Flags().StringVar(&entityType, "entity-type", "", "Type of the record the run is about, for example Workorder")
	cmd.Flags().StringVar(&entityGUID, "entity-guid", "", "GUID of that record")
	return cmd
}

type flowRun struct {
	GUID            string        `json:"guid"`
	AutomationGUID  string        `json:"automationGuid"`
	AutomationName  string        `json:"automationName"`
	WorkflowVersion int           `json:"workflowVersion"`
	Status          string        `json:"status"`
	IsDryRun        bool          `json:"isDryRun"`
	StartedAtUtc    string        `json:"startedAtUtc"`
	CompletedAtUtc  string        `json:"completedAtUtc"`
	StepCount       int           `json:"stepCount"`
	FailedStepCount int           `json:"failedStepCount"`
	ErrorSummary    string        `json:"errorSummary"`
	Steps           []flowRunStep `json:"steps"`
}

type flowRunStep struct {
	GUID         string `json:"guid"`
	NodeType     string `json:"nodeType"`
	NodeLabel    string `json:"nodeLabel"`
	Sequence     int    `json:"sequence"`
	Status       string `json:"status"`
	ErrorCode    string `json:"errorCode"`
	ErrorSummary string `json:"errorSummary"`
	DurationMs   *int   `json:"durationMs"`
	TakenHandle  string `json:"takenHandle"`
}

func (f flowCLI) runs() *cobra.Command {
	var status string
	var page, size int
	cmd := &cobra.Command{
		Use: "runs [flow-guid]", Args: cobra.MaximumNArgs(1),
		Short: "List runs, newest first",
		RunE: func(cmd *cobra.Command, args []string) error {
			if page < 1 || size < 1 || size > 100 {
				return errors.New("use --page 1 or more and --page-size 1 to 100")
			}
			body := map[string]any{"pageNumber": page, "pageSize": size}
			if len(args) == 1 {
				id, err := flowGUID("flow", args[0])
				if err != nil {
					return err
				}
				body["automationGuid"] = id
			}
			if status != "" {
				body["status"] = status
			}
			api, err := f.factory()
			if err != nil {
				return err
			}
			var raw json.RawMessage
			if err = flowCall(cmd.Context(), api, http.MethodPost, "/runs/search", body, &raw); err != nil {
				return err
			}
			var result struct {
				Items      []flowRun `json:"items"`
				TotalItems int       `json:"totalItems"`
				TotalPages int       `json:"totalPages"`
			}
			if err = json.Unmarshal(raw, &result); err != nil {
				return errors.New("unexpected workflow response from UteamUP")
			}
			return f.emit(raw, func() {
				out := cmd.OutOrStdout()
				if len(result.Items) == 0 {
					fmt.Fprintln(out, "No runs found.")
					return
				}
				rows := [][]string{{"RUN", "STATUS", "FLOW", "VERSION", "STARTED", "STEPS", "FAILED"}}
				for _, run := range result.Items {
					state := run.Status
					if run.IsDryRun {
						state += " (test)"
					}
					rows = append(rows, []string{run.GUID, state, run.AutomationName, strconv.Itoa(run.WorkflowVersion),
						run.StartedAtUtc, strconv.Itoa(run.StepCount), strconv.Itoa(run.FailedStepCount)})
				}
				printFlowRows(out, rows)
				fmt.Fprintf(out, "\nPage %d of %d, %d runs\n", page, result.TotalPages, result.TotalItems)
			})
		},
	}
	cmd.Flags().StringVar(&status, "status", "", "Only runs with this status, for example failed, running, waiting or succeeded")
	cmd.Flags().IntVar(&page, "page", 1, "Page number")
	cmd.Flags().IntVar(&size, "page-size", 25, "Runs per page (1 to 100)")
	return cmd
}

func (f flowCLI) detail() *cobra.Command {
	return &cobra.Command{
		Use: "detail <run-guid>", Args: cobra.ExactArgs(1),
		Short: "Show one run with every step and its GUID",
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := flowGUID("run", args[0])
			if err != nil {
				return err
			}
			api, err := f.factory()
			if err != nil {
				return err
			}
			var raw json.RawMessage
			if err = flowCall(cmd.Context(), api, http.MethodGet, "/runs/"+id, nil, &raw); err != nil {
				return err
			}
			var run flowRun
			if err = json.Unmarshal(raw, &run); err != nil {
				return errors.New("unexpected workflow response from UteamUP")
			}
			return f.emit(raw, func() { printFlowRun(cmd.OutOrStdout(), id, run) })
		},
	}
}

func printFlowRun(out io.Writer, id string, run flowRun) {
	kind := "Live run"
	if run.IsDryRun {
		kind = "Simulation"
	}
	fmt.Fprintf(out, "%s of %s, version %d: %s\n", kind, plainTableText(run.AutomationName), run.WorkflowVersion, plainTableText(run.Status))
	fmt.Fprintf(out, "Started %s, finished %s\n", plainTableText(run.StartedAtUtc), plainTableText(firstText(run.CompletedAtUtc, "not yet")))
	if run.ErrorSummary != "" {
		fmt.Fprintln(out, plainTableText(run.ErrorSummary))
	}
	rows := [][]string{{"#", "STEP", "TYPE", "NAME", "STATUS", "MS", "PATH", "ERROR"}}
	failed := ""
	for _, step := range run.Steps {
		duration := ""
		if step.DurationMs != nil {
			duration = strconv.Itoa(*step.DurationMs)
		}
		rows = append(rows, []string{strconv.Itoa(step.Sequence), step.GUID, step.NodeType, step.NodeLabel, step.Status, duration, step.TakenHandle, firstText(step.ErrorSummary, step.ErrorCode)})
		if step.Status == "failed" && step.NodeType == "action" && validPublicGUID(step.GUID) {
			failed = step.GUID
		}
	}
	printFlowRows(out, rows)
	if run.Status == "failed" && !run.IsDryRun && failed != "" {
		fmt.Fprintf(out, "\nIf the cause is fixed: ut it flow rerun %s --step %s\n", id, failed)
	}
}

func (f flowCLI) rerun() *cobra.Command {
	var step string
	cmd := &cobra.Command{
		Use: "rerun <run-guid> --step <step-guid>", Args: cobra.ExactArgs(1),
		Short: "Continue a failed live run from its failed action",
		Long: `Continue a failed live run from its failed action. Completed steps are not repeated.
UteamUP refuses when continuing would be unsafe, for example after a new version was published.
Find the step GUID with "ut it flow detail".`,
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := flowGUID("run", args[0])
			if err != nil {
				return err
			}
			if step, err = flowGUID("step", step); err != nil {
				return err
			}
			api, err := f.factory()
			if err != nil {
				return err
			}
			var result flowExecution
			err = flowCall(cmd.Context(), api, http.MethodPost, "/runs/"+id+"/steps/"+step+"/rerun", nil, &result)
			if flowStatus(err) == http.StatusNotFound {
				return errors.New("this run cannot continue from that step. It must be the failed action of a failed live run, " +
					"the same version must still be published and turned on, and the company must have room for another run")
			}
			if err != nil {
				return unconfirmed(err, "ut it flow detail "+id)
			}
			return f.finish(cmd, result)
		},
	}
	cmd.Flags().StringVar(&step, "step", "", "GUID of the failed step")
	_ = cmd.MarkFlagRequired("step")
	return cmd
}
