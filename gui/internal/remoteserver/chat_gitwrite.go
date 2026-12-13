package remoteserver

import "context"

// remoteCallInfo is the trusted, per-call capability context a remote dispatch
// attaches to the context handed to a service method. It is never derived from
// client arguments, so a guest cannot widen its own ceiling by sending a value.
type remoteCallInfo struct {
	gitWrite bool
}

type remoteCallKey struct{}

// WithRemoteGitWrite marks ctx as a remote call and records whether that device
// may originate host-side Git writes for this call. Callers must set it only
// after the device's permissions have been resolved for the live request.
func WithRemoteGitWrite(ctx context.Context, gitWrite bool) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, remoteCallKey{}, remoteCallInfo{gitWrite: gitWrite})
}

// RemoteGitWrite reports the Git-write ceiling of a service call. A local
// (non-remote) call has no marker and is allowed to write Git. A remote call is
// capped by the CapGitWrite grant resolved for that request; a missing grant
// denies Git writes but leaves ordinary chat allowed.
func RemoteGitWrite(ctx context.Context) (allowed bool, remote bool) {
	if ctx == nil {
		return true, false
	}
	info, ok := ctx.Value(remoteCallKey{}).(remoteCallInfo)
	if !ok {
		return true, false
	}
	return info.gitWrite, true
}
