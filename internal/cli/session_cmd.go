package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"time"

	sessionsdk "git.woa.com/roczzhang/agent-runtime/session-service-sdk-go"
	v1 "git.woa.com/roczzhang/agent-runtime/session-service/api/v1"
	"git.woa.com/roczzhang/agent-runtime/session-service/pkg/model"
	"github.com/TencentCloudAgentRuntime/ags-cli/internal/config"
	"github.com/TencentCloudAgentRuntime/ags-cli/internal/output"
	"github.com/spf13/cobra"
)

type sessionService interface {
	CreateSession(context.Context, *v1.CreateSessionRequest) (*v1.CreateSessionResponse, error)
	DescribeSession(context.Context, *v1.DescribeSessionRequest) (*v1.DescribeSessionResponse, error)
	DescribeSessions(context.Context, *v1.DescribeSessionsRequest) (*v1.DescribeSessionsResponse, error)
	DeleteSession(context.Context, *v1.DeleteSessionRequest) (*v1.DeleteSessionResponse, error)
	ModifySessionTitle(context.Context, *v1.ModifySessionTitleRequest) (*v1.ModifySessionTitleResponse, error)
}

var newSessionService = func() (sessionService, error) {
	endpoint := config.GetSessionEndpoint()
	if endpoint == "" {
		return nil, output.NewUsageError(
			"MISSING_SESSION_ENDPOINT",
			"session endpoint is required",
			"Set AGR_SESSION_ENDPOINT, pass --session-endpoint, or run 'agr config set session_endpoint <url>'.",
		)
	}
	client, err := sessionsdk.New(endpoint, sessionsdk.WithTimeout(30*time.Second))
	if err != nil {
		return nil, err
	}
	return client, nil
}

var sessionCmd = newSessionCommand()

func init() {
	rootCmd.AddCommand(sessionCmd)
}

func newSessionCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "session",
		Short: "Manage internal Agent Engine sessions",
		Long:  "Manage sessions through the internal Agent Engine session-service API.",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return cmd.Help()
		},
	}
	cmd.AddCommand(
		newSessionCreateCommand(),
		newSessionGetCommand(),
		newSessionListCommand(),
		newSessionDeleteCommand(),
		newSessionUpdateTitleCommand(),
	)
	return cmd
}

func newSessionCreateCommand() *cobra.Command {
	var req sessionCreateOptions
	cmd := &cobra.Command{
		Use:     "create",
		Short:   "Create a session",
		Example: exampleBlocks(`agr session create --app-name demo --user-id alice --session-id s-1 --title "First chat" --state '{"counter":0}'`),
		Args:    cobra.NoArgs,
		RunE: Wrap("session.create", func(cmd *cobra.Command, args []string) (*CmdResult, error) {
			return runSessionCreate(cmd.Context(), req)
		}),
	}
	addRequiredSessionFlags(cmd, &req.AppName, &req.UserID, &req.SessionID)
	cmd.Flags().StringVar(&req.Title, "title", "", "session title")
	cmd.Flags().StringVar(&req.StateJSON, "state", "{}", "initial session state as JSON object")
	return cmd
}

func newSessionGetCommand() *cobra.Command {
	var req sessionGetOptions
	cmd := &cobra.Command{
		Use:     "get",
		Short:   "Describe a session",
		Example: exampleBlocks("agr session get --app-name demo --user-id alice --session-id s-1"),
		Args:    cobra.NoArgs,
		RunE: Wrap("session.get", func(cmd *cobra.Command, args []string) (*CmdResult, error) {
			return runSessionGet(cmd.Context(), req)
		}),
	}
	addRequiredSessionFlags(cmd, &req.AppName, &req.UserID, &req.SessionID)
	cmd.Flags().IntVar(&req.NumRecentEvents, "num-recent-events", 0, "number of recent events to include")
	cmd.Flags().StringVar(&req.AfterTimestamp, "after-timestamp", "", "only include events after this RFC3339 timestamp")
	return cmd
}

func newSessionListCommand() *cobra.Command {
	var req sessionListOptions
	cmd := &cobra.Command{
		Use:     "list",
		Short:   "List sessions",
		Example: exampleBlocks("agr session list --app-name demo --user-id alice"),
		Args:    cobra.NoArgs,
		RunE: Wrap("session.list", func(cmd *cobra.Command, args []string) (*CmdResult, error) {
			return runSessionList(cmd.Context(), req)
		}),
	}
	cmd.Flags().StringVar(&req.AppName, "app-name", "", "application name")
	_ = cmd.MarkFlagRequired("app-name")
	cmd.Flags().StringVar(&req.UserID, "user-id", "", "filter by user id")
	cmd.Flags().IntVar(&req.Offset, "offset", 0, "pagination offset")
	cmd.Flags().IntVar(&req.Limit, "limit", 20, "pagination limit")
	return cmd
}

func newSessionDeleteCommand() *cobra.Command {
	var req sessionIdentityOptions
	cmd := &cobra.Command{
		Use:     "delete",
		Short:   "Delete a session",
		Example: exampleBlocks("agr session delete --app-name demo --user-id alice --session-id s-1"),
		Args:    cobra.NoArgs,
		RunE: Wrap("session.delete", func(cmd *cobra.Command, args []string) (*CmdResult, error) {
			return runSessionDelete(cmd.Context(), req)
		}),
	}
	addRequiredSessionFlags(cmd, &req.AppName, &req.UserID, &req.SessionID)
	return cmd
}

func newSessionUpdateTitleCommand() *cobra.Command {
	var req sessionUpdateTitleOptions
	cmd := &cobra.Command{
		Use:     "update-title",
		Short:   "Update a session title",
		Example: exampleBlocks(`agr session update-title --app-name demo --user-id alice --session-id s-1 --title "New title"`),
		Args:    cobra.NoArgs,
		RunE: Wrap("session.update-title", func(cmd *cobra.Command, args []string) (*CmdResult, error) {
			return runSessionUpdateTitle(cmd.Context(), req)
		}),
	}
	addRequiredSessionFlags(cmd, &req.AppName, &req.UserID, &req.SessionID)
	cmd.Flags().StringVar(&req.Title, "title", "", "new session title")
	_ = cmd.MarkFlagRequired("title")
	return cmd
}

func addRequiredSessionFlags(cmd *cobra.Command, appName, userID, sessionID *string) {
	cmd.Flags().StringVar(appName, "app-name", "", "application name")
	cmd.Flags().StringVar(userID, "user-id", "", "user id")
	cmd.Flags().StringVar(sessionID, "session-id", "", "session id")
	_ = cmd.MarkFlagRequired("app-name")
	_ = cmd.MarkFlagRequired("user-id")
	_ = cmd.MarkFlagRequired("session-id")
}

type sessionIdentityOptions struct {
	AppName   string
	UserID    string
	SessionID string
}

type sessionCreateOptions struct {
	sessionIdentityOptions
	Title     string
	StateJSON string
}

type sessionGetOptions struct {
	sessionIdentityOptions
	NumRecentEvents int
	AfterTimestamp  string
}

type sessionListOptions struct {
	AppName string
	UserID  string
	Offset  int
	Limit   int
}

type sessionUpdateTitleOptions struct {
	sessionIdentityOptions
	Title string
}

func runSessionCreate(ctx context.Context, opts sessionCreateOptions) (*CmdResult, error) {
	state, err := parseSessionState(opts.StateJSON)
	if err != nil {
		return nil, err
	}
	client, err := sessionClient()
	if err != nil {
		return nil, err
	}
	resp, err := client.CreateSession(ctx, &v1.CreateSessionRequest{
		AppName:   opts.AppName,
		UserId:    opts.UserID,
		SessionId: opts.SessionID,
		Title:     opts.Title,
		State:     state,
	})
	if err != nil {
		return nil, sessionError(err)
	}
	data := sessionResponseData(resp.RequestId, resp.Session)
	return withSessionMeta(OKWithEffects(data, renderSession(resp.Session), output.Effect{Kind: "create", Resource: "session", Id: opts.SessionID})), nil
}

func runSessionGet(ctx context.Context, opts sessionGetOptions) (*CmdResult, error) {
	client, err := sessionClient()
	if err != nil {
		return nil, err
	}
	resp, err := client.DescribeSession(ctx, &v1.DescribeSessionRequest{
		AppName:         opts.AppName,
		UserId:          opts.UserID,
		SessionId:       opts.SessionID,
		NumRecentEvents: opts.NumRecentEvents,
		AfterTimestamp:  opts.AfterTimestamp,
	})
	if err != nil {
		return nil, sessionError(err)
	}
	return withSessionMeta(OK(sessionResponseData(resp.RequestId, resp.Session), renderSession(resp.Session))), nil
}

func runSessionList(ctx context.Context, opts sessionListOptions) (*CmdResult, error) {
	client, err := sessionClient()
	if err != nil {
		return nil, err
	}
	resp, err := client.DescribeSessions(ctx, &v1.DescribeSessionsRequest{
		AppName: opts.AppName,
		UserId:  opts.UserID,
		Offset:  opts.Offset,
		Limit:   opts.Limit,
	})
	if err != nil {
		return nil, sessionError(err)
	}
	data := map[string]any{
		"RequestId":  resp.RequestId,
		"Sessions":   sessionsData(resp.Sessions),
		"TotalCount": resp.TotalCount,
	}
	return withSessionMeta(OK(data, renderSessionList(resp.Sessions, int(resp.TotalCount)))), nil
}

func runSessionDelete(ctx context.Context, opts sessionIdentityOptions) (*CmdResult, error) {
	client, err := sessionClient()
	if err != nil {
		return nil, err
	}
	resp, err := client.DeleteSession(ctx, &v1.DeleteSessionRequest{
		AppName:   opts.AppName,
		UserId:    opts.UserID,
		SessionId: opts.SessionID,
	})
	if err != nil {
		return nil, sessionError(err)
	}
	data := map[string]any{"RequestId": resp.RequestId, "SessionId": opts.SessionID}
	return withSessionMeta(OKWithEffects(data, func(w io.Writer) {
		fmt.Fprintf(w, "Deleted session %s\n", opts.SessionID)
	}, output.Effect{Kind: "delete", Resource: "session", Id: opts.SessionID})), nil
}

func runSessionUpdateTitle(ctx context.Context, opts sessionUpdateTitleOptions) (*CmdResult, error) {
	client, err := sessionClient()
	if err != nil {
		return nil, err
	}
	resp, err := client.ModifySessionTitle(ctx, &v1.ModifySessionTitleRequest{
		AppName:   opts.AppName,
		UserId:    opts.UserID,
		SessionId: opts.SessionID,
		Title:     opts.Title,
	})
	if err != nil {
		return nil, sessionError(err)
	}
	return withSessionMeta(OKWithEffects(sessionResponseData(resp.RequestId, resp.Session), renderSession(resp.Session), output.Effect{Kind: "update", Resource: "session", Id: opts.SessionID})), nil
}

func sessionClient() (sessionService, error) {
	if err := config.ValidateBasics(); err != nil {
		return nil, newConfigUsageError(err)
	}
	return newSessionService()
}

func withSessionMeta(result *CmdResult) *CmdResult {
	if result == nil {
		return nil
	}
	if result.MetaExtra == nil {
		result.MetaExtra = map[string]any{}
	}
	result.MetaExtra["SessionEndpoint"] = config.GetSessionEndpoint()
	return result
}

func parseSessionState(raw string) (map[string]interface{}, error) {
	if raw == "" {
		return map[string]interface{}{}, nil
	}
	var state map[string]interface{}
	if err := json.Unmarshal([]byte(raw), &state); err != nil {
		return nil, output.NewUsageError("INVALID_JSON_FLAG", fmt.Sprintf("invalid --state JSON: %v", err), "Pass a JSON object, for example: --state '{}'.")
	}
	if state == nil {
		return nil, output.NewUsageError("INVALID_JSON_FLAG", "--state must be a JSON object", "Pass a JSON object, for example: --state '{}'.")
	}
	return state, nil
}

func sessionError(err error) error {
	var apiErr *sessionsdk.APIError
	if !errors.As(err, &apiErr) {
		return err
	}
	failure := &output.Failure{
		Code:    apiErr.Code,
		Kind:    output.KindGenericError,
		Message: apiErr.Message,
		Details: map[string]any{
			"RequestId":  apiErr.RequestId,
			"HTTPStatus": apiErr.HTTPStatus,
		},
	}
	switch {
	case errors.Is(err, sessionsdk.ErrSessionNotFound):
		failure.Kind = output.KindNotFound
		failure.Hint = "Run 'agr session list --app-name <app> --user-id <user>' to find available sessions."
	case errors.Is(err, sessionsdk.ErrSessionIdDuplicate):
		failure.Kind = output.KindConflict
		failure.Hint = "Use a different --session-id or run 'agr session get' to inspect the existing session."
	case errors.Is(err, sessionsdk.ErrRequestLimitExceeded):
		failure.Kind = output.KindRateLimit
		failure.Retryable = true
		failure.Hint = "Retry after a brief wait."
	case errors.Is(err, sessionsdk.ErrAppNameEmpty), errors.Is(err, sessionsdk.ErrUserIdEmpty),
		errors.Is(err, sessionsdk.ErrSessionIdEmpty), errors.Is(err, sessionsdk.ErrInvalidParameter),
		errors.Is(err, sessionsdk.ErrTitleTooLong):
		failure.Kind = output.KindUsage
	default:
		if apiErr.HTTPStatus == httpStatusUnauthorized || apiErr.HTTPStatus == httpStatusForbidden {
			failure.Kind = output.KindAuthOrPermission
		}
	}
	return output.NewCLIError(failure)
}

const (
	httpStatusUnauthorized = 401
	httpStatusForbidden    = 403
)

func sessionResponseData(requestID string, session *model.Session) map[string]any {
	return map[string]any{
		"RequestId": requestID,
		"Session":   sessionData(session),
	}
}

func sessionData(session *model.Session) map[string]any {
	if session == nil {
		return nil
	}
	data := map[string]any{
		"SessionId":  session.SessionId,
		"AppName":    session.AppName,
		"UserId":     session.UserId,
		"Title":      session.Title,
		"State":      session.State,
		"CreateTime": formatSessionTime(session.CreateTime),
		"UpdateTime": formatSessionTime(session.UpdateTime),
	}
	if len(session.Events) > 0 {
		data["Events"] = session.Events
	}
	return data
}

func sessionsData(sessions []*model.Session) []map[string]any {
	out := make([]map[string]any, 0, len(sessions))
	for _, session := range sessions {
		out = append(out, sessionData(session))
	}
	return out
}

func renderSession(session *model.Session) func(io.Writer) {
	return func(w io.Writer) {
		if session == nil {
			fmt.Fprintln(w, "No session returned")
			return
		}
		printKV(w, []KeyValue{
			{Key: "session_id", Value: session.SessionId},
			{Key: "app_name", Value: session.AppName},
			{Key: "user_id", Value: session.UserId},
			{Key: "title", Value: session.Title},
			{Key: "create_time", Value: formatSessionTime(session.CreateTime)},
			{Key: "update_time", Value: formatSessionTime(session.UpdateTime)},
			{Key: "events", Value: strconv.Itoa(len(session.Events))},
		})
	}
}

func renderSessionList(sessions []*model.Session, total int) func(io.Writer) {
	return func(w io.Writer) {
		rows := make([][]string, 0, len(sessions))
		for _, session := range sessions {
			rows = append(rows, []string{
				session.SessionId,
				session.AppName,
				session.UserId,
				session.Title,
				formatSessionTime(session.UpdateTime),
			})
		}
		printTableWithPagination(w, []string{"SESSION_ID", "APP_NAME", "USER_ID", "TITLE", "UPDATE_TIME"}, rows, len(rows), total)
	}
}

func formatSessionTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format(time.RFC3339)
}
