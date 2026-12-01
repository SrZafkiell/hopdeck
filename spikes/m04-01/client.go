//go:build thirdparty && !noplugin

package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/aws/smithy-go/middleware"
	"github.com/mmmorris1975/ssm-session-client/ssmclient"
)

// thirdParty is mode b: the third-party client library opens the session and runs it
// inside this process, while a heartbeat stands for the rest of the app. The library
// calls StartSession itself, so a middleware on its AWS configuration reads the session
// ID from the answer: the redactor learns it before anything prints it, and the run can
// end the session.
func thirdParty(t target) {
	ctx := context.Background()
	cfg, err := awsConfig(ctx, t)
	if err != nil {
		fail(err)
	}
	ids := make(chan string, 1)
	cfg.APIOptions = append(cfg.APIOptions, func(stack *middleware.Stack) error {
		return stack.Initialize.Add(middleware.InitializeMiddlewareFunc("SpikeSessionID",
			func(ctx context.Context, in middleware.InitializeInput, next middleware.InitializeHandler) (middleware.InitializeOutput, middleware.Metadata, error) {
				out, metadata, err := next.HandleInitialize(ctx, in)
				if answer, ok := out.Result.(*ssm.StartSessionOutput); ok && answer.SessionId != nil {
					red.add(*answer.SessionId)
					select {
					case ids <- *answer.SessionId:
					default:
					}
				}
				return out, metadata, err
			}), middleware.After)
	})
	local, err := freePort()
	if err != nil {
		fail(err)
	}
	flush := capturePlugin()
	heartbeat()
	began := time.Now()
	go func() {
		err := ssmclient.PortPluginSession(ctx, cfg, &ssmclient.PortForwardingInput{
			Target:     t.Instance,
			Host:       t.Host,
			RemotePort: t.Port,
			LocalPort:  local,
		})
		if err != nil {
			fail(fmt.Errorf("the client: %w", err))
		}
		say("the client returned without an error\n")
	}()
	var id string
	select {
	case id = <-ids:
	case <-time.After(30 * time.Second):
		fail(errors.New("StartSession did not answer within 30 s"))
	}
	survive(ctx, ssm.NewFromConfig(cfg), id, local, began, flush)
}
