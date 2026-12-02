// Event the shell emits when the environment changes or the event stream may have missed events (for example after
// a reconnect). Listeners re-read their state from the engine when it fires.
export const ENV_RESYNC_EVENT = 'env:resync';
