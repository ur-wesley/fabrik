package canvasacp

import "context"


// SteerProvider is implemented by providers that accept mid-run supplements.
type SteerProvider interface {
	InjectSupplement(ctx context.Context, handle SessionHandle, text string) error
}
